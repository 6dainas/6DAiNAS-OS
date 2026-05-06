/**
 * 6DAiNAS-OS Cloudflare Worker
 * Serves the installer at https://install.6dainas.cloud
 *
 * Setup:
 *   1. Deploy this Worker to Cloudflare Workers
 *   2. Add a custom domain: install.6dainas.cloud → this Worker
 *
 * Routes:
 *   GET /             → install.sh (latest installer)
 *   GET /uninstall    → uninstall.sh
 *   GET /update       → 6dainas-update.sh
 *   GET /stable       → always latest stable installer
 *   GET /dev          → always latest dev installer
 */

const GITHUB_RAW = "https://raw.githubusercontent.com/iampmpksamy/6DAiNAS-OS/main";
const GITHUB_API = "https://api.github.com/repos/iampmpksamy/6DAiNAS-OS/releases";

const ROUTES = {
  "/":           { path: "install.sh",                  type: "installer" },
  "/install":    { path: "install.sh",                  type: "installer" },
  "/uninstall":  { path: "installer/uninstall.sh",      type: "script"    },
  "/update":     { path: "scripts/6dainas-update.sh",   type: "script"    },
};

addEventListener("fetch", event => {
  event.respondWith(handleRequest(event.request));
});

async function handleRequest(request) {
  const url = new URL(request.url);
  const path = url.pathname.replace(/\/+$/, "") || "/";

  // Health check
  if (path === "/health" || path === "/ping") {
    return new Response(JSON.stringify({ status: "ok", service: "6DAiNAS-OS installer" }), {
      headers: { "Content-Type": "application/json" }
    });
  }

  const route = ROUTES[path];

  if (!route) {
    return new Response(getHelpPage(), {
      status: 200,
      headers: { "Content-Type": "text/plain; charset=utf-8" }
    });
  }

  // Fetch the script from GitHub
  const scriptUrl = `${GITHUB_RAW}/${route.path}`;
  const response = await fetch(scriptUrl, {
    headers: {
      "User-Agent": "6DAiNAS-OS-Installer-Worker/1.0",
      "Accept": "text/plain"
    }
  });

  if (!response.ok) {
    return new Response(
      `# Error: Could not fetch installer from GitHub\n# URL: ${scriptUrl}\n# Status: ${response.status}\n`,
      { status: 502, headers: { "Content-Type": "text/plain" } }
    );
  }

  const script = await response.text();

  return new Response(script, {
    headers: {
      "Content-Type": "text/plain; charset=utf-8",
      "Cache-Control": "no-cache, no-store, must-revalidate",
      "X-Installer-Version": "2.0",
      "X-Source": scriptUrl,
    }
  });
}

function getHelpPage() {
  return `
6DAiNAS-OS Installer Service
━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━

Install (stable):
  curl -fsSL https://install.6dainas.cloud | sudo bash

Install (dev channel):
  curl -fsSL https://install.6dainas.cloud | sudo bash -s -- --dev

Install (specific version):
  curl -fsSL https://install.6dainas.cloud | sudo bash -s -- --version v1.0.3

Uninstall:
  curl -fsSL https://install.6dainas.cloud/uninstall | sudo bash

━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━
Powered by 6D AI NAS — India 🇮🇳
Developed by IAMPMPKSAMY
━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━
`.trim();
}
