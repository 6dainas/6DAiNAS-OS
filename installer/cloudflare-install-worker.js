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
//   GITHUB_TOKEN   fine-grained token with only `contents: read`, on only
//                  the 6dainas/6DAiNAS-OS repo. Required because the repo is
//                  private and GitHub's public download URL returns 404
//                  for anonymous requests regardless of release state.
//
// Optional env:
//   GITHUB_OWNER   defaults to "6dainas"
//   GITHUB_REPO    defaults to "6DAiNAS-OS"
//   ALLOW_PRERELEASE  defaults to "true". Set to "false" to restore the
//                     v1 behavior that 404'd prereleases. The release
//                     workflow marks betas (v0.6.0-beta.11) as prereleases,
//                     so "false" hides them.
//   RATE_LIMITER      a Workers rate limiting binding (#60), for example
//                     simple = { limit = 60, period = 60 }. Counts requests
//                     per client IP; one install makes about 12.
//
// Caching (#60): GitHub is asked for the release list at most once a minute
// per Cloudflare location, and for each script or package once per release.
// Tags and file names are looked up in that list, so made-up ones cost no
// GitHub request. If GitHub fails or the token's quota is used up, the last
// good list (up to a day old) and the cached files keep installs working.

const SCRIPT_ROUTES = {
  '/':              'installer/install.sh',
  '/install.sh':    'installer/install.sh',
  '/uninstall.sh':  'installer/6dainas-uninstall.sh',
  '/update':        'installer/update.sh',
  '/update.sh':     'installer/update.sh',
  '/upgrade.sh':    'installer/upgrade.sh',
};

const RELEASES_PREFIX = '/releases/';

const RELEASE_LIST_TTL = 60;
const RELEASE_LIST_STALE_TTL = 24 * 3600;
const FILE_TTL = 24 * 3600;
// Never fetched: only names entries in this location's cache.
const CACHE_ORIGIN = 'https://cache.6dainas-install.internal';

export default {
  async fetch(request, env, ctx) {
    if (request.method !== 'GET' && request.method !== 'HEAD') {
      return new Response('Method not allowed', { status: 405 });
    }

    const owner = env.GITHUB_OWNER || '6dainas';
    const repo = env.GITHUB_REPO || '6DAiNAS-OS';
    const allowPrerelease = (env.ALLOW_PRERELEASE ?? 'true').toLowerCase() !== 'false';

    if (!env.GITHUB_TOKEN) {
      return new Response('Worker misconfigured: GITHUB_TOKEN unset', { status: 500 });
    }

    if (env.RATE_LIMITER) {
      const key = request.headers.get('cf-connecting-ip') || 'unknown';
      const { success } = await env.RATE_LIMITER.limit({ key });
      if (!success) {
        return new Response('Too many requests, try again in a minute', {
          status: 429,
          headers: { 'retry-after': '60' },
        });
      }
    }

    const url = new URL(request.url);
    const github = { env, ctx, owner, repo, allowPrerelease, head: request.method === 'HEAD' };

    if (Object.prototype.hasOwnProperty.call(SCRIPT_ROUTES, url.pathname)) {
      return serveRepoFile(github, SCRIPT_ROUTES[url.pathname]);
    }

    if (url.pathname.startsWith(RELEASES_PREFIX)) {
      const parts = url.pathname.slice(RELEASES_PREFIX.length).split('/');
      if (parts.length !== 2 || !parts[0] || !parts[1]) {
        return new Response('404: Not Found', { status: 404 });
      }
      const [tag, filename] = parts;
      return serveReleaseAsset(github, tag, filename);
    }

    return new Response('404: Not Found', { status: 404 });
  },
};

function cacheStore() {
  return globalThis.caches ? globalThis.caches.default : undefined;
}

async function cacheGet(key) {
  const cache = cacheStore();
  return cache ? cache.match(new Request(CACHE_ORIGIN + key)) : undefined;
}

// Stores in the background, so the client does not wait for it.
function cachePut(ctx, key, response, ttl) {
  const cache = cacheStore();
  if (!cache) {
    return;
  }
  const stored = new Response(response.body, response);
  stored.headers.set('cache-control', `public, max-age=${ttl}`);
  const done = cache.put(new Request(CACHE_ORIGIN + key), stored).catch(() => {});
  if (ctx && ctx.waitUntil) {
    ctx.waitUntil(done);
  }
}

// The published releases, newest first, or null when GitHub can't be reached
// and no copy is left. Drafts are dropped, and prereleases too when
// ALLOW_PRERELEASE is "false".
export async function publishedReleases({ env, ctx, owner, repo, allowPrerelease }) {
  const key = `/${owner}/${repo}/releases`;
  let cached = await cacheGet(key);
  if (!cached) {
    let body = null;
    try {
      const res = await fetch(`https://api.github.com/repos/${owner}/${repo}/releases?per_page=100`, {
        headers: githubHeaders(env, 'application/vnd.github+json'),
      });
      if (res.ok) {
        const releases = await res.json();
        // Keep only what is used; drafts never enter the cache.
        body = JSON.stringify(
          (Array.isArray(releases) ? releases : [])
            .filter((r) => r && !r.draft && typeof r.tag_name === 'string')
            .map((r) => ({
              tag_name: r.tag_name,
              prerelease: Boolean(r.prerelease),
              assets: (r.assets || []).map(({ id, name, url, size, content_type }) => ({
                id, name, url, size, content_type,
              })),
            })),
        );
      }
    } catch {
      // Network error: fall back to the older copy below.
    }
    if (body !== null) {
      cachePut(ctx, key, new Response(body), RELEASE_LIST_TTL);
      cachePut(ctx, `${key}/stale`, new Response(body), RELEASE_LIST_STALE_TTL);
      cached = new Response(body);
    } else {
      cached = await cacheGet(`${key}/stale`);
    }
  }
  if (!cached) {
    return null;
  }
  return (await cached.json()).filter((r) => allowPrerelease || !r.prerelease);
}

// Serves a file from the cache, or fetches it from GitHub and caches it.
async function serveFile({ env, ctx, head }, key, upstreamUrl, accept, headers) {
  if (head) {
    return new Response(null, { status: 200, headers });
  }
  const cached = await cacheGet(key);
  if (cached) {
    return new Response(cached.body, { status: 200, headers });
  }
  const res = await fetch(upstreamUrl, { headers: githubHeaders(env, accept), redirect: 'follow' });
  if (res.status === 404) {
    return new Response('404: Not Found', { status: 404 });
  }
  if (!res.ok) {
    return new Response(`Upstream error: ${res.status}`, { status: 502 });
  }
  if (!cacheStore()) {
    return new Response(res.body, { status: 200, headers });
  }
  const [toClient, toCache] = res.body.tee();
  cachePut(ctx, key, new Response(toCache, { headers }), FILE_TTL);
  return new Response(toClient, { status: 200, headers });
}

// Scripts are served as they are in the latest release tag, never from a
// branch (#12): a push to main does not reach installers until it is
// released, and the release's installer verifies the packages of that same
// release against its (signed) checksums.txt.
async function serveRepoFile(github, path) {
  const releases = await publishedReleases(github);
  if (!releases || !releases.length) {
    return new Response('No published release', { status: 503 });
  }
  const release = releases[0];
  const tag = release.tag_name;
  const { owner, repo } = github;
  // A version that is deleted and released again gets new asset ids, so its
  // scripts are not served from the old release's cache entry.
  const build = release.assets.reduce((max, a) => Math.max(max, Number(a.id) || 0), 0);
  return serveFile(
    github,
    `/${owner}/${repo}/scripts/${encodeURIComponent(tag)}/${build}/${path}`,
    `https://api.github.com/repos/${owner}/${repo}/contents/${path}?ref=${encodeURIComponent(tag)}`,
    'application/vnd.github.raw',
    {
      'content-type': 'text/x-shellscript; charset=utf-8',
      'cache-control': 'public, max-age=300',
      'x-6dainas-release': tag,
    },
  );
}

async function serveReleaseAsset(github, tag, filename) {
  const releases = await publishedReleases(github);
  if (!releases) {
    return new Response('Upstream error: no release list', { status: 502 });
  }
  const release = releases.find((r) => r.tag_name === tag);
  if (!release) {
    return new Response(`Release ${tag} not found`, { status: 404 });
  }
  const asset = release.assets.find((a) => a.name === filename);
  if (!asset) {
    return new Response(`Asset ${filename} not found`, { status: 404 });
  }
  const { owner, repo } = github;
  return serveFile(
    github,
    `/${owner}/${repo}/assets/${asset.id}`,
    asset.url,
    'application/octet-stream',
    {
      'content-type': asset.content_type || 'application/octet-stream',
      'content-length': String(asset.size),
      'content-disposition': `attachment; filename="${asset.name}"`,
      'cache-control': 'public, max-age=3600',
    },
  );
}

function githubHeaders(env, accept) {
  return {
    'authorization': `Bearer ${env.GITHUB_TOKEN}`,
    'accept': accept,
    'user-agent': '6dainas-install-worker',
    'x-github-api-version': '2022-11-28',
  };
}
