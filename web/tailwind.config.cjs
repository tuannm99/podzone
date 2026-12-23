const preset = require("@metap/ui/tailwind-preset").default;

// `@metap/ui/style.css` has the reset. platform-ui ships its source, so its classes are found here.
module.exports = {
  presets: [preset],
  corePlugins: { preflight: false },
  content: [
    "./index.html",
    "./src/**/*.{ts,tsx}",
    "./node_modules/@metap/platform-ui/src/**/*.{ts,tsx}",
  ],
};
