import { instance } from "@/service/service";

const BASE = "/v2/app_management";

// ─── Compose Methods (/compose) ──────────────────────────────────────────────
// Mirrors the OpenAPI operationIds in services/app-management/api/.../openapi.yaml

const compose = {
  // GET /compose/{id}
  myComposeApp(id, params = {}) {
    return instance.get(`${BASE}/compose/${encodeURIComponent(id)}`, { params });
  },

  // POST /compose  (body: YAML string)
  installComposeApp(composeYAML, dryRun = false, checkPort = false) {
    return instance.post(`${BASE}/compose`, composeYAML, {
      params: { dry_run: dryRun, check_port: checkPort },
      headers: { "Content-Type": "application/yaml" },
    });
  },

  // PUT /compose/{id}  (apply new settings)
  applyComposeAppSettings(id, composeYAML, dryRun = false, checkPort = false) {
    return instance.put(`${BASE}/compose/${encodeURIComponent(id)}`, composeYAML, {
      params: { dry_run: dryRun, check_port: checkPort },
      headers: { "Content-Type": "application/yaml" },
    });
  },

  // PATCH /compose/{id}  (pull latest images)
  updateComposeApp(id) {
    return instance.patch(`${BASE}/compose/${encodeURIComponent(id)}`);
  },

  // DELETE /compose/{id}
  uninstallComposeApp(id, deleteConfigFolder = false) {
    return instance.delete(`${BASE}/compose/${encodeURIComponent(id)}`, {
      params: { delete_config_folder: deleteConfigFolder },
    });
  },

  // PUT /compose/{id}/status  (body: { status: "start"|"stop"|"restart" })
  setComposeAppStatus(id, status) {
    return instance.put(`${BASE}/compose/${encodeURIComponent(id)}/status`, { status });
  },

  // GET /compose/{id}/containers
  composeAppContainers(id) {
    return instance.get(`${BASE}/compose/${encodeURIComponent(id)}/containers`);
  },

  // GET /compose/{id}/logs
  composeAppLogs(id, lines = 1000) {
    return instance.get(`${BASE}/compose/${encodeURIComponent(id)}/logs`, { params: { lines } });
  },

  // GET /compose/{id}/healthcheck
  checkComposeAppHealthByID(id) {
    return instance.get(`${BASE}/compose/${encodeURIComponent(id)}/healthcheck`);
  },
};

// ─── AppStore Methods (/appstore, /apps) ──────────────────────────────────────

const appStore = {
  // GET /appstore
  appStoreList() {
    return instance.get(`${BASE}/appstore`);
  },

  // POST /appstore?url={url}
  registerAppStore(url) {
    return instance.post(`${BASE}/appstore`, null, { params: { url } });
  },

  // DELETE /appstore/{id}
  unregisterAppStore(id) {
    return instance.delete(`${BASE}/appstore/${encodeURIComponent(id)}`);
  },

  // GET /categories
  categoryList() {
    return instance.get(`${BASE}/categories`);
  },

  // GET /apps?category=&author_type=&recommend=
  composeAppStoreInfoList(category, authorType, recommend) {
    const params = {};
    if (category !== undefined) params.category = category;
    if (authorType !== undefined) params.author_type = authorType;
    if (recommend !== undefined) params.recommend = recommend;
    return instance.get(`${BASE}/apps`, { params });
  },

  // GET /apps/{id}
  composeAppStoreInfo(id) {
    return instance.get(`${BASE}/apps/${encodeURIComponent(id)}`);
  },

  // GET /apps/{id}/compose   (pass { headers: { accept: 'application/yaml' } } for raw YAML)
  composeApp(id, config = {}) {
    return instance.get(`${BASE}/apps/${encodeURIComponent(id)}/compose`, config);
  },
};

// ─── Internal Methods (/web) ──────────────────────────────────────────────────

const appGrid = {
  // GET /web/appgrid
  getAppGrid() {
    return instance.get(`${BASE}/web/appgrid`);
  },
};

// ─── Exports (same shape expected by main.js and all components) ──────────────

const appManagement = { compose, appStore };
const appCompose = compose;

export default { appManagement, appGrid, appCompose };
