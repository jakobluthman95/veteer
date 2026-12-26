const React = require("react");
const web = require("react-native-web");
const standin = require("dogumentor-native/standin");

const params = new URLSearchParams(typeof location === "undefined" ? "" : location.search);
const os = params.get("pv-platform") === "android" ? "android" : "ios";
const missing = standin.make("react-native");

const roles = { imagebutton: "button", togglebutton: "button", keyboardkey: "button", header: "heading", image: "img", adjustable: "slider", none: "presentation", summary: "region", text: null, label: null, scrollbar: null };
const checkable = /^(checkbox|radio|switch|menuitemcheckbox|menuitemradio|option)$/;
const selectable = /^(tab|option|row|gridcell|treeitem)$/;
const expandable = /^(button|link|combobox|menuitem|tab|checkbox|row|treeitem|switch|application)$/;
const handled = ["accessibilityState", "accessibilityValue", "accessibilityLabelledBy", "accessibilityLiveRegion", "accessibilityElementsHidden", "importantForAccessibility", "accessibilityViewIsModal", "accessibilityHint", "accessibilityActions", "onAccessibilityAction", "accessible", "data-pv-src", "hitSlop"];

const slop = (v) => (typeof v === "number" ? [v, v, v, v] : v ? [v.top || 0, v.right || 0, v.bottom || 0, v.left || 0] : null);

function adaptProps(p, kind) {
  const out = { ...p };
  for (const k of handled) if (k !== "hitSlop") delete out[k];
  const role = p.role || p.accessibilityRole;
  const aria = role ? (role in roles ? roles[role] : role) : null;
  if (role) {
    delete out.accessibilityRole;
    if (aria) out.role = aria;
    else delete out.role;
  }
  const on = kind === "switch" ? "switch" : aria;
  const state = p.accessibilityState || {};
  const set = (k, v) => {
    if (v !== undefined && v !== null && out[k] === undefined) out[k] = v;
  };
  if (state.disabled) set("aria-disabled", true);
  if (state.busy !== undefined) set("aria-busy", state.busy);
  if (state.checked !== undefined) set(checkable.test(on) ? "aria-checked" : on === "button" ? "aria-pressed" : "data-none", state.checked);
  if (state.selected !== undefined) {
    if (selectable.test(on)) set("aria-selected", state.selected);
    else if (on === "button") set("aria-pressed", state.selected);
    else if (on === "radio" || on === "checkbox") set("aria-checked", state.selected);
    else if (on === "link" && state.selected) set("aria-current", true);
  }
  if (state.expanded !== undefined && expandable.test(on)) set("aria-expanded", state.expanded);
  delete out["data-none"];
  const value = p.accessibilityValue || {};
  set("aria-valuemin", value.min);
  set("aria-valuemax", value.max);
  set("aria-valuenow", value.now);
  set("aria-valuetext", value.text);
  set("aria-label", p.accessibilityLabel);
  delete out.accessibilityLabel;
  if (p.accessibilityLabelledBy) set("aria-labelledby", [].concat(p.accessibilityLabelledBy).join(" "));
  if (p.accessibilityLiveRegion) set("aria-live", p.accessibilityLiveRegion === "none" ? "off" : p.accessibilityLiveRegion);
  if (p.accessibilityElementsHidden || p.importantForAccessibility === "no-hide-descendants") set("aria-hidden", true);
  if (p.accessibilityViewIsModal) set("aria-modal", true);
  if (kind === "image") set("aria-label", p.alt);
  if (kind === "view" && p.accessible && !out.role && out["aria-label"]) out.role = "group";
  const data = { ...p.dataSet };
  if (p["data-pv-src"]) data.pvSrc = p["data-pv-src"];
  if (kind === "press" && p.accessible !== false || kind === "text" && p.onPress) {
    data.pvPress = role || "none";
    const s = slop(p.hitSlop);
    if (s) data.pvSlop = s.join(",");
  }
  if (Object.keys(data).length) out.dataSet = data;
  return out;
}

function adapt(name, kind) {
  const Base = web[name];
  if (!Base) return Base;
  const Own = React.forwardRef((props, ref) => React.createElement(Base, { ...adaptProps(props, kind), ref }));
  for (const k of Object.keys(Base)) if (!["$$typeof", "render", "type", "compare", "displayName", "defaultProps"].includes(k)) Own[k] = Base[k];
  Own.displayName = name;
  return Own;
}

const own = {};
for (const n of ["Pressable", "TouchableOpacity", "TouchableHighlight", "TouchableWithoutFeedback", "TouchableNativeFeedback"]) own[n] = adapt(n, "press");
own.View = adapt("View", "view");
own.Text = adapt("Text", "text");
own.TextInput = adapt("TextInput", "input");
own.Switch = adapt("Switch", "switch");
own.Image = adapt("Image", "image");
own.ImageBackground = adapt("ImageBackground", "background");
own.ScrollView = adapt("ScrollView", "scroll");
own.SafeAreaView = adapt("SafeAreaView", "safe");
own.KeyboardAvoidingView = adapt("KeyboardAvoidingView", "safe");
own.ActivityIndicator = adapt("ActivityIndicator", "progress");
own.Image.resolveAssetSource = (s) => (typeof s === "string" ? { uri: s } : s);
own.TouchableNativeFeedback.Ripple = own.TouchableNativeFeedback.SelectableBackground = own.TouchableNativeFeedback.SelectableBackgroundBorderless = () => undefined;
own.TouchableNativeFeedback.canUseNativeForeground = () => false;

own.Animated = { ...web.Animated };
for (const n of ["View", "Text", "Image"]) own.Animated[n] = web.Animated.createAnimatedComponent(own[n]);

const theme = () => (window.__pvTheme && window.__pvTheme.get()) || web.Appearance.getColorScheme() || "light";
own.useColorScheme = () => {
  const system = web.useColorScheme();
  const picked = React.useSyncExternalStore((f) => (window.__pvTheme ? window.__pvTheme.subscribe(f) : () => {}), () => (window.__pvTheme ? window.__pvTheme.get() : null));
  return picked || system || "light";
};
own.Appearance = { ...web.Appearance, getColorScheme: theme, setColorScheme() {} };

const modules = {
  PlatformConstants: { forceTouchAvailable: false, interfaceIdiom: "phone", isTesting: false },
  SettingsManager: { settings: {}, setValues() {} },
  I18nManager: { isRTL: false, doLeftAndRightSwapInRTL: true, localeIdentifier: "en_US" },
};
own.NativeModules = new Proxy(modules, { get: (t, k) => (k in t ? t[k] : typeof k === "symbol" ? undefined : missing[k]) });
own.TurboModuleRegistry = { get: (n) => modules[n] || null, getEnforcing: (n) => own.NativeModules[n] };
own.requireNativeComponent = (n) => standin.component("react-native", n);
own.codegenNativeComponent = own.requireNativeComponent;
own.UIManager = { ...web.UIManager, getViewManagerConfig: () => null, hasViewManagerConfig: () => false, setLayoutAnimationEnabledExperimental() {}, dispatchViewManagerCommand() {} };
own.PermissionsAndroid = {
  PERMISSIONS: new Proxy({}, { get: (_, k) => String(k) }),
  RESULTS: { GRANTED: "granted", DENIED: "denied", NEVER_ASK_AGAIN: "never_ask_again" },
  check: async () => false,
  request: async () => "denied",
  requestMultiple: async () => ({}),
};
own.ToastAndroid = { SHORT: 0, LONG: 1, TOP: 0, BOTTOM: 1, CENTER: 2, show() {}, showWithGravity() {}, showWithGravityAndOffset() {} };
own.ActionSheetIOS = { showActionSheetWithOptions() {}, showShareActionSheetWithOptions() {}, dismissActionSheet() {} };
own.Settings = { get() {}, set() {}, watchKeys: () => 0, clearWatch() {} };
own.DevSettings = { addMenuItem() {}, reload() {} };
own.NativeEventEmitter = class {
  addListener() {
    return { remove() {} };
  }
  removeAllListeners() {}
  removeSubscription() {}
  emit() {}
  listenerCount() {
    return 0;
  }
};
own.DrawerLayoutAndroid = standin.component("react-native", "DrawerLayoutAndroid");
own.PushNotificationIOS = missing.PushNotificationIOS;
own.TVEventHandler = function () {};
own.Systrace = { beginEvent() {}, endEvent() {}, isEnabled: () => false };
own.DynamicColorIOS = (c) => (theme() === "dark" ? c.dark : c.light);
const systemColors = { label: "#000000", secondaryLabel: "#3c3c4399", systemBackground: "#ffffff", secondarySystemBackground: "#f2f2f7", systemBlue: "#007aff", systemRed: "#ff3b30", systemGreen: "#34c759", systemGray: "#8e8e93", separator: "#3c3c434a", link: "#007aff" };
own.PlatformColor = (...names) => names.map((n) => systemColors[n]).find(Boolean) || "#8e8e93";
own.StatusBar = Object.assign(function StatusBar() {
  return null;
}, web.StatusBar, { currentHeight: os === "android" ? 24 : undefined, setBarStyle() {}, setHidden() {}, setBackgroundColor() {}, setTranslucent() {}, pushStackEntry: () => ({}), popStackEntry() {}, replaceStackEntry: () => ({}) });
own.RootTagContext = React.createContext(0);
own.I18nManager = web.I18nManager || { isRTL: false, allowRTL() {}, forceRTL() {}, swapLeftAndRightInRTL() {}, getConstants: () => ({ isRTL: false }) };
own.unstable_batchedUpdates = (f, a) => f(a);

module.exports = { ...web, ...own };
