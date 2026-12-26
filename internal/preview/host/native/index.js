const base = require("react-native");

const params = new URLSearchParams(typeof location === "undefined" ? "" : location.search);
const os = params.get("pv-platform") === "android" ? "android" : "ios";

module.exports = {
  ...base,
  Platform: {
    OS: os,
    Version: os === "ios" ? "18.0" : 35,
    isPad: false,
    isTV: false,
    isTesting: false,
    isVision: false,
    constants: { reactNativeVersion: { major: 0, minor: 0, patch: 0 }, isTesting: false },
    select: (o) => (os in o ? o[os] : "native" in o ? o.native : o.default),
  },
};
