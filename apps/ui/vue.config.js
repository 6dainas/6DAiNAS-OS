const webpack = require("webpack");
const NodePolyfillPlugin = require("node-polyfill-webpack-plugin");
// Vue CLI and webpack apply their production config only for this exact value.
const isProd = process.env.NODE_ENV === "production";

// The Vue CLI mode this command runs in (`--mode x`, or `build`'s default).
function cliMode(argv = process.argv.slice(2)) {
	const i = argv.findIndex((arg) => arg === "--mode" || arg.startsWith("--mode="));
	if (i !== -1) return argv[i].startsWith("--mode=") ? argv[i].slice("--mode=".length) : argv[i + 1];
	return argv[0] === "build" && !argv.includes("--watch") ? "production" : undefined;
}

// .env files never override a variable that is already set, so a NODE_ENV
// exported in the shell (e.g. "development") would silently turn a
// production build into a development one with Vue devtools enabled.
if (cliMode() === "production" && !isProd) {
	throw new Error(
		"A production build needs NODE_ENV=production, but the environment sets NODE_ENV to another value. " +
			"Unset NODE_ENV (or set it to production) and build again."
	);
}

module.exports = {
	publicPath: "/",
	runtimeCompiler: true,
	lintOnSave: false,
	productionSourceMap: false,
	pluginOptions: {},
	css: {
		loaderOptions: {
			sass: {
				sassOptions: {
					includePaths: ["./node_modules", "./src/assets"],
				},
			},
		},
	},

	chainWebpack: (config) => {
		config.module
			.rule("mjs")
			.test(/\.mjs$/)
			.type("javascript/auto")
			.include.add(/node_modules/)
			.end();
		const oneOfsMap = config.module.rule("scss").oneOfs.store;
		oneOfsMap.forEach((item) => {
			item.use("style-resources-loader")
				.loader("style-resources-loader")
				.options({
					patterns: ["./src/assets/scss/common/_variables.scss", "./src/assets/scss/common/_color.scss"],
				})
				.end();
		});
		config.plugin("ignore").use(
			new webpack.IgnorePlugin({
				resourceRegExp: /^\.\/locale$/, // 这是一个示例，忽略所有 locale 文件
				contextRegExp: /moment$/, // 这是一个示例，只在 moment 库中忽略
			})
		);

		// Extend Vue CLI's own DefinePlugin instead of replacing it. Vue CLI
		// exposes only NODE_ENV, BASE_URL and VUE_APP_* variables to the client;
		// never serialise the whole build environment into the public bundle.
		config.plugin("define").tap((args) => {
			args[0].BUILT_TIME = JSON.stringify(Date());
			return args;
		});
		// 添加 NodePolyfillPlugin wbepack5 专用插件
		config.plugin("node-polyfill").use(NodePolyfillPlugin);

		// Production only
		if (isProd) {
			config.output.filename("[name].[contenthash:8].js").end();
			config.output.chunkFilename("[name].[contenthash:8].js").end();
			config.optimization.minimize(true);
			config.optimization.splitChunks({
				chunks: "all",
			});

			config.optimization
				.minimizer("css")
				.use(require("css-minimizer-webpack-plugin"), [
					{ minimizerOptions: { preset: ["default", { discardComments: { removeAll: true } }] } },
				]);
		} else {
			// Development only
			config.plugin('webpack-bundle-analyzer')
				.use(require('webpack-bundle-analyzer').BundleAnalyzerPlugin)
		}
	},
	devServer: {
		open: true,
		port: 8080,
		hot: true,
		proxy: {
			"/v1": {
				target: `http://${process.env.VUE_APP_DEV_IP}:${process.env.VUE_APP_DEV_PORT}`,
				changeOrigin: true,
			},
			"/v2": {
				target: `http://${process.env.VUE_APP_DEV_IP}:${process.env.VUE_APP_DEV_PORT}`,
				changeOrigin: true,
			},
		},
	},
};
