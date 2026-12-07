// Cloudflare Worker for install.6dainas.cloud
//
// Reference implementation. The production Worker lives in the 6DAiNAS
// Cloudflare account; this file documents the contract and provides a
// working replacement that does NOT filter out prereleases.
//
// Routes (scripts come from the latest published release tag, not from a
// branch):
//   GET /                              → installer/install.sh
//   GET /install.sh                    → installer/install.sh
//   GET /uninstall.sh                  → installer/6dainas-uninstall.sh
//   GET /update | /update.sh           → installer/update.sh
//   GET /upgrade.sh                    → installer/upgrade.sh
//   GET /releases/<tag>/<filename>     → GitHub release asset for that tag,
//                                        prereleases INCLUDED (this is the
//                                        difference from the v1 Worker that
//                                        produced Installer-Bug-11).
//
// Required env (set via wrangler secret / dashboard):
//   GITHUB_TOKEN   PAT or fine-grained token with `contents: read` on the
//                  6dainas/6DAiNAS-OS repo. Required because the repo is
//                  private and GitHub's public download URL returns 404
//                  for anonymous requests regardless of release state.
//
// Optional env:
//   GITHUB_OWNER   defaults to "6dainas"
//   GITHUB_REPO    defaults to "6DAiNAS-OS"
//   ALLOW_PRERELEASE  defaults to "true". Set to "false" to restore the
//                     v1 behavior that 404'd prereleases.

const SCRIPT_ROUTES = {
  '/':              'installer/install.sh',
  '/install.sh':    'installer/install.sh',
  '/uninstall.sh':  'installer/6dainas-uninstall.sh',
  '/update':        'installer/update.sh',
  '/update.sh':     'installer/update.sh',
  '/upgrade.sh':    'installer/upgrade.sh',
};

const RELEASES_PREFIX = '/releases/';

export default {
  async fetch(request, env) {
    if (request.method !== 'GET' && request.method !== 'HEAD') {
      return new Response('Method not allowed', { status: 405 });
    }

    const owner = env.GITHUB_OWNER || '6dainas';
    const repo = env.GITHUB_REPO || '6DAiNAS-OS';
    const allowPrerelease = (env.ALLOW_PRERELEASE ?? 'true').toLowerCase() !== 'false';

    if (!env.GITHUB_TOKEN) {
      return new Response('Worker misconfigured: GITHUB_TOKEN unset', { status: 500 });
    }

    const url = new URL(request.url);

    if (Object.prototype.hasOwnProperty.call(SCRIPT_ROUTES, url.pathname)) {
      return serveRepoFile(env, owner, repo, SCRIPT_ROUTES[url.pathname], { allowPrerelease });
    }

    if (url.pathname.startsWith(RELEASES_PREFIX)) {
      const parts = url.pathname.slice(RELEASES_PREFIX.length).split('/');
      if (parts.length !== 2 || !parts[0] || !parts[1]) {
        return new Response('404: Not Found', { status: 404 });
      }
      const [tag, filename] = parts;
      return serveReleaseAsset(env, owner, repo, tag, filename, { allowPrerelease });
    }

    return new Response('404: Not Found', { status: 404 });
  },
};

// The newest published (non-draft) release; prereleases count unless
// ALLOW_PRERELEASE is "false". GitHub lists releases newest first.
export async function latestReleaseTag(env, owner, repo, { allowPrerelease }) {
  const res = await fetch(`https://api.github.com/repos/${owner}/${repo}/releases?per_page=30`, {
    headers: githubHeaders(env, 'application/vnd.github+json'),
  });
  if (!res.ok) {
    return null;
  }
  const releases = await res.json();
  const release = (Array.isArray(releases) ? releases : []).find(
    (r) => r && !r.draft && (allowPrerelease || !r.prerelease) && typeof r.tag_name === 'string',
  );
  return release ? release.tag_name : null;
}

// Scripts are served as they are in the latest release tag, never from a
// branch (#12): a push to main does not reach installers until it is
// released, and the release's installer verifies the packages of that same
// release against its (signed) checksums.txt.
async function serveRepoFile(env, owner, repo, path, { allowPrerelease }) {
  const tag = await latestReleaseTag(env, owner, repo, { allowPrerelease });
  if (!tag) {
    return new Response('No published release', { status: 503 });
  }
  const apiUrl = `https://api.github.com/repos/${owner}/${repo}/contents/${path}?ref=${encodeURIComponent(tag)}`;
  const res = await fetch(apiUrl, {
    headers: githubHeaders(env, 'application/vnd.github.raw'),
  });
  if (res.status === 404) {
    return new Response('404: Not Found', { status: 404 });
  }
  if (!res.ok) {
    return new Response(`Upstream error: ${res.status}`, { status: 502 });
  }
  return new Response(res.body, {
    status: 200,
    headers: {
      'content-type': 'text/x-shellscript; charset=utf-8',
      'cache-control': 'public, max-age=300',
      'x-6dainas-release': tag,
    },
  });
}

async function serveReleaseAsset(env, owner, repo, tag, filename, { allowPrerelease }) {
  const tagUrl = `https://api.github.com/repos/${owner}/${repo}/releases/tags/${encodeURIComponent(tag)}`;
  const tagRes = await fetch(tagUrl, { headers: githubHeaders(env, 'application/vnd.github+json') });

  if (tagRes.status === 404) {
    return new Response(`Release ${tag} not found`, { status: 404 });
  }
  if (!tagRes.ok) {
    return new Response(`Upstream error: ${tagRes.status}`, { status: 502 });
  }

  const release = await tagRes.json();

  if (release.draft) {
    return new Response('404: Not Found', { status: 404 });
  }
  if (release.prerelease && !allowPrerelease) {
    return new Response('404: Not Found', { status: 404 });
  }

  const asset = (release.assets || []).find((a) => a.name === filename);
  if (!asset) {
    return new Response(`Asset ${filename} not found`, { status: 404 });
  }

  const assetRes = await fetch(asset.url, {
    headers: githubHeaders(env, 'application/octet-stream'),
    redirect: 'follow',
  });

  if (!assetRes.ok) {
    return new Response(`Upstream error: ${assetRes.status}`, { status: 502 });
  }

  return new Response(assetRes.body, {
    status: 200,
    headers: {
      'content-type': asset.content_type || 'application/octet-stream',
      'content-length': String(asset.size),
      'content-disposition': `attachment; filename="${asset.name}"`,
      'cache-control': 'public, max-age=3600',
    },
  });
}

function githubHeaders(env, accept) {
  return {
    'authorization': `Bearer ${env.GITHUB_TOKEN}`,
    'accept': accept,
    'user-agent': '6dainas-install-worker',
    'x-github-api-version': '2022-11-28',
  };
}
