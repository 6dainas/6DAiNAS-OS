import { instance } from "@/service/service";

const BASE = "/v2/app_management";

// ─── Compose Methods (/compose-apps) ─────────────────────────────────────────
// Mirrors the OpenAPI paths in services/app-management/api/.../openapi.yaml
// Backend registers routes at /compose-apps/:id (not /compose/:id).

const compose = {
  // GET /compose-apps/{id}
  myComposeApp(id, params = {}) {
    return instance.get(`${BASE}/compose-apps/${encodeURIComponent(id)}`, { params });
  },

  // POST /compose-apps  (body: YAML string)
  installComposeApp(composeYAML, dryRun = false, checkPort = false) {
    return instance.post(`${BASE}/compose-apps`, composeYAML, {
      params: { dry_run: dryRun, check_port: checkPort },
      headers: { "Content-Type": "application/yaml" },
    });
  },

  // PUT /compose-apps/{id}/settings  (apply new compose YAML)
  applyComposeAppSettings(id, composeYAML, dryRun = false, checkPort = false) {
    return instance.put(`${BASE}/compose-apps/${encodeURIComponent(id)}/settings`, composeYAML, {
      params: { dry_run: dryRun, check_port: checkPort },
      headers: { "Content-Type": "application/yaml" },
    });
  },

  // PUT /compose-apps/{id}  (pull latest images and update)
  updateComposeApp(id) {
    return instance.put(`${BASE}/compose-apps/${encodeURIComponent(id)}`);
  },

  // DELETE /compose-apps/{id}
  uninstallComposeApp(id, deleteConfigFolder = false) {
    return instance.delete(`${BASE}/compose-apps/${encodeURIComponent(id)}`, {
      params: { delete_config_folder: deleteConfigFolder },
    });
  },

  // PUT /compose-apps/{id}/status  (body: { status: "start"|"stop"|"restart" })
  setComposeAppStatus(id, status) {
    return instance.put(`${BASE}/compose-apps/${encodeURIComponent(id)}/status`, { status });
  },

  // GET /compose-apps/{id}/containers
  composeAppContainers(id) {
    return instance.get(`${BASE}/compose-apps/${encodeURIComponent(id)}/containers`);
  },

  // GET /compose-apps/{id}/logs
  composeAppLogs(id, lines = 1000) {
    return instance.get(`${BASE}/compose-apps/${encodeURIComponent(id)}/logs`, { params: { lines } });
  },

  // GET /compose-apps/{id}/health
  checkComposeAppHealthByID(id) {
    return instance.get(`${BASE}/compose-apps/${encodeURIComponent(id)}/health`);
  },
};

// ─── AppStore Methods (/appstore, /apps) ──────────────────────────────────────

const appStore = {
  // GET /appstore/list
  appStoreList() {
    return instance.get(`${BASE}/appstore/list`);
  },

  // POST /appstore?url={url}
  registerAppStore(url) {
    return instance.post(`${BASE}/appstore`, null, { params: { url } });
  },

  // DELETE /appstore/{id}
  unregisterAppStore(id) {
    return instance.delete(`${BASE}/appstore/${encodeURIComponent(id)}`);
  },

  // GET /appstore/categories
  categoryList() {
    return instance.get(`${BASE}/appstore/categories`);
  },

  // GET /appstore/apps?category=&author_type=&recommend=
  composeAppStoreInfoList(category, authorType, recommend) {
    const params = {};
    if (category !== undefined) params.category = category;
    if (authorType !== undefined) params.author_type = authorType;
    if (recommend !== undefined) params.recommend = recommend;
    return instance.get(`${BASE}/appstore/apps`, { params });
  },

  // GET /appstore/apps/{id}
  composeAppStoreInfo(id) {
    return instance.get(`${BASE}/appstore/apps/${encodeURIComponent(id)}`);
  },

  // GET /appstore/apps/{id}/compose   (pass { headers: { accept: 'application/yaml' } } for raw YAML)
  composeApp(id, config = {}) {
    return instance.get(`${BASE}/appstore/apps/${encodeURIComponent(id)}/compose`, config);
  },

  // GET /appstore/apps/{id}/tag  (main service stable tag)
  composeAppMainStableTag(id) {
    return instance.get(`${BASE}/appstore/apps/${encodeURIComponent(id)}/tag`);
  },

  // GET /appstore/apps/{id}/services/{serviceName}/tag
  composeAppServiceStableTag(id, serviceName) {
    return instance.get(`${BASE}/appstore/apps/${encodeURIComponent(id)}/services/${encodeURIComponent(serviceName)}/tag`);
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
