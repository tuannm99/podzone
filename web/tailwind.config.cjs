const preset = require("@metap/ui/tailwind-preset").default;

// `@metap/ui/style.css` has the reset. platform-ui ships its source, so its classes are found here.
// Those of `@metap/ui` are made here once more: a class of a smaller screen in its sheet would
// otherwise lose against a plain one of ours, which comes later.
module.exports = {
  presets: [preset],
  corePlugins: { preflight: false },
  content: [
    "./index.html",
    "./src/**/*.{ts,tsx}",
    "./node_modules/@metap/ui/dist/**/*.js",
    "./node_modules/@metap/platform-ui/src/**/*.{ts,tsx}",
  ],
};
