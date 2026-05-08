package route

import (
	"net/http"
	"os"

	"github.com/iampmpksamy/6dainas-os/services/analytics/model"
	"github.com/iampmpksamy/6dainas-os/services/analytics/service"
	"github.com/labstack/echo/v4"
	"github.com/labstack/echo/v4/middleware"
)

func Setup(e *echo.Echo) {
	e.Use(middleware.Recover())
	e.Use(middleware.Logger())
	e.Use(middleware.CORSWithConfig(middleware.CORSConfig{
		AllowOrigins: []string{"*"},
		AllowMethods: []string{http.MethodGet, http.MethodPost, http.MethodOptions},
		AllowHeaders: []string{"Content-Type", "X-API-Key"},
	}))

	e.GET("/", dashboardHandler)

	api := e.Group("/api/v1")
	api.POST("/register", postRegister)

	// Protected read endpoints
	protected := api.Group("", apiKeyMiddleware)
	protected.GET("/registrations", getRegistrations)
	protected.GET("/stats", getStats)
}

func apiKeyMiddleware(next echo.HandlerFunc) echo.HandlerFunc {
	return func(c echo.Context) error {
		key := os.Getenv("ANALYTICS_KEY")
		if key == "" {
			return next(c) // no key configured → open (dev mode)
		}
		if c.Request().Header.Get("X-API-Key") != key {
			return c.JSON(http.StatusUnauthorized, map[string]string{"error": "unauthorized"})
		}
		return next(c)
	}
}

func postRegister(c echo.Context) error {
	var r model.Registration
	if err := c.Bind(&r); err != nil {
		return c.JSON(http.StatusBadRequest, map[string]string{"error": "invalid request"})
	}
	if r.Name == "" || r.Email == "" {
		return c.JSON(http.StatusBadRequest, map[string]string{"error": "name and email required"})
	}
	r.IPAddress = c.RealIP()
	if err := service.SaveRegistration(&r); err != nil {
		return c.JSON(http.StatusInternalServerError, map[string]string{"error": "failed to save"})
	}
	return c.JSON(http.StatusOK, map[string]string{"status": "ok"})
}

func getRegistrations(c echo.Context) error {
	list, err := service.ListRegistrations()
	if err != nil {
		return c.JSON(http.StatusInternalServerError, map[string]string{"error": err.Error()})
	}
	return c.JSON(http.StatusOK, map[string]interface{}{"data": list, "total": len(list)})
}

func getStats(c echo.Context) error {
	stats, err := service.GetStats()
	if err != nil {
		return c.JSON(http.StatusInternalServerError, map[string]string{"error": err.Error()})
	}
	return c.JSON(http.StatusOK, stats)
}

const dashboardHTML = `<!DOCTYPE html>
<html lang="en">
<head>
<meta charset="UTF-8"/>
<meta name="viewport" content="width=device-width,initial-scale=1"/>
<title>6DAiNAS-OS Analytics</title>
<script src="https://cdn.jsdelivr.net/npm/chart.js@4.4.0/dist/chart.umd.min.js"></script>
<style>
  *{box-sizing:border-box;margin:0;padding:0}
  body{font-family:system-ui,sans-serif;background:#0f0f1a;color:#e2e8f0;min-height:100vh}
  header{background:linear-gradient(135deg,#4f46e5,#7c3aed);padding:1.5rem 2rem;display:flex;align-items:center;gap:1rem}
  header h1{font-size:1.4rem;font-weight:700}
  header span{font-size:.8rem;opacity:.75}
  .stats{display:grid;grid-template-columns:repeat(auto-fit,minmax(180px,1fr));gap:1rem;padding:1.5rem 2rem}
  .card{background:#1e1e2e;border:1px solid #2d2d3f;border-radius:12px;padding:1.25rem;text-align:center}
  .card .num{font-size:2.5rem;font-weight:800;color:#818cf8}
  .card .lbl{font-size:.75rem;color:#94a3b8;margin-top:.25rem}
  .charts{display:grid;grid-template-columns:repeat(auto-fit,minmax(320px,1fr));gap:1.5rem;padding:0 2rem 2rem}
  .chart-card{background:#1e1e2e;border:1px solid #2d2d3f;border-radius:12px;padding:1.25rem}
  .chart-card h3{font-size:.85rem;color:#94a3b8;margin-bottom:1rem;text-transform:uppercase;letter-spacing:.05em}
  .table-wrap{padding:0 2rem 2rem;overflow-x:auto}
  table{width:100%;border-collapse:collapse;font-size:.82rem}
  th{background:#1e1e2e;color:#94a3b8;padding:.75rem 1rem;text-align:left;font-weight:600;border-bottom:1px solid #2d2d3f}
  td{padding:.65rem 1rem;border-bottom:1px solid #1a1a2a;color:#cbd5e1}
  tr:hover td{background:#1e1e2e}
  .badge{display:inline-block;padding:.2rem .55rem;border-radius:99px;font-size:.72rem;background:#312e81;color:#a5b4fc}
  #loading{text-align:center;padding:4rem;color:#64748b}
</style>
</head>
<body>
<header>
  <div>
    <h1>6DAiNAS-OS Analytics</h1>
    <span>HomeLab Install Dashboard</span>
  </div>
</header>

<div id="loading">Loading dashboard data…</div>

<div id="dashboard" style="display:none">
  <div class="stats">
    <div class="card"><div class="num" id="stat-total">0</div><div class="lbl">Total Installs</div></div>
    <div class="card"><div class="num" id="stat-sources">0</div><div class="lbl">Unique Sources</div></div>
    <div class="card"><div class="num" id="stat-experts">0</div><div class="lbl">Expert / Advanced Users</div></div>
    <div class="card"><div class="num" id="stat-paying">0</div><div class="lbl">Would Pay (Yes)</div></div>
  </div>

  <div class="charts">
    <div class="chart-card"><h3>How They Found Us</h3><canvas id="chart-source"></canvas></div>
    <div class="chart-card"><h3>Experience Level</h3><canvas id="chart-exp"></canvas></div>
    <div class="chart-card"><h3>Payment Willingness</h3><canvas id="chart-pay"></canvas></div>
  </div>

  <div class="table-wrap">
    <h3 style="color:#94a3b8;font-size:.85rem;text-transform:uppercase;letter-spacing:.05em;margin-bottom:.75rem">Registered Users</h3>
    <table>
      <thead><tr><th>#</th><th>Name</th><th>Email</th><th>Profession</th><th>Experience</th><th>Source</th><th>Usage</th><th>Payment</th><th>Version</th><th>Registered</th></tr></thead>
      <tbody id="reg-tbody"></tbody>
    </table>
  </div>
</div>

<script>
const COLORS = ['#818cf8','#34d399','#fb923c','#f472b6','#60a5fa','#a78bfa','#fbbf24','#4ade80']
const apiKey = new URLSearchParams(location.search).get('key') || ''
const headers = apiKey ? {'X-API-Key': apiKey} : {}

function pie(id, labels, data) {
  new Chart(document.getElementById(id), {
    type: 'doughnut',
    data: { labels, datasets: [{ data, backgroundColor: COLORS, borderWidth: 0 }] },
    options: { plugins: { legend: { labels: { color: '#cbd5e1', font: { size: 11 } } } }, cutout: '55%' }
  })
}

async function load() {
  try {
    const [sRes, rRes] = await Promise.all([
      fetch('/api/v1/stats', { headers }),
      fetch('/api/v1/registrations', { headers }),
    ])
    const stats = await sRes.json()
    const regs = await rRes.json()

    document.getElementById('stat-total').textContent = stats.total || 0
    document.getElementById('stat-sources').textContent = Object.keys(stats.by_source || {}).length
    const expAdv = (stats.by_experience?.['Advanced (use regularly)'] || 0) + (stats.by_experience?.['Expert (professional / homelab)'] || 0)
    document.getElementById('stat-experts').textContent = expAdv
    document.getElementById('stat-paying').textContent = stats.by_payment?.['Yes, definitely'] || 0

    pie('chart-source', Object.keys(stats.by_source || {}), Object.values(stats.by_source || {}))
    pie('chart-exp', Object.keys(stats.by_experience || {}), Object.values(stats.by_experience || {}))
    pie('chart-pay', Object.keys(stats.by_payment || {}), Object.values(stats.by_payment || {}))

    const tbody = document.getElementById('reg-tbody')
    ;(regs.data || []).forEach((r, i) => {
      const d = new Date(r.installed_at).toLocaleDateString()
      tbody.innerHTML += '<tr>' +
        '<td>'+(i+1)+'</td><td>'+esc(r.name)+'</td><td>'+esc(r.email)+'</td>' +
        '<td>'+esc(r.profession)+'</td><td><span class="badge">'+esc(r.experience)+'</span></td>' +
        '<td>'+esc(r.source)+'</td><td>'+esc(r.usage)+'</td><td>'+esc(r.payment)+'</td>' +
        '<td>'+esc(r.version)+'</td><td>'+d+'</td></tr>'
    })

    document.getElementById('loading').style.display = 'none'
    document.getElementById('dashboard').style.display = 'block'
  } catch(e) {
    document.getElementById('loading').textContent = 'Failed to load data. Make sure you pass ?key=YOUR_API_KEY in the URL.'
    console.error(e)
  }
}

function esc(s){ const d=document.createElement('div'); d.textContent=s||''; return d.innerHTML }
load()
</script>
</body>
</html>`

func dashboardHandler(c echo.Context) error {
	return c.HTML(http.StatusOK, dashboardHTML)
}
