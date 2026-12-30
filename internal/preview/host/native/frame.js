const React = require("react");
const { View } = require("react-native");

const h = React.createElement;
const real = (load) => {
  try {
    const m = load();
    return m && !m.__vtrStandIn ? m : null;
  } catch {
    return null;
  }
};
const area = real(() => require("react-native-safe-area-context"));
const nav = real(() => require("@react-navigation/native"));
const elements = real(() => require("@react-navigation/elements"));
const tabs = real(() => require("@react-navigation/bottom-tabs"));
const redux = real(() => require("react-redux"));
const forms = real(() => require("react-hook-form"));
const gestures = real(() => require("react-native-gesture-handler"));

const params = new URLSearchParams(location.search);
const android = params.get("pv-platform") === "android";
const insets = android ? { top: 24, right: 0, bottom: 24, left: 0 } : { top: 59, right: 0, bottom: 34, left: 0 };

let report = () => {};

function SafeArea({ children }) {
  const [size, setSize] = React.useState({ width: innerWidth, height: innerHeight });
  React.useEffect(() => {
    const on = () => setSize({ width: innerWidth, height: innerHeight });
    addEventListener("resize", on);
    return () => removeEventListener("resize", on);
  }, []);
  const frame = React.useMemo(() => ({ x: 0, y: 0, ...size }), [size]);
  return h(area.SafeAreaFrameContext.Provider, { value: frame }, h(area.SafeAreaInsetsContext.Provider, { value: insets }, children));
}

const Current = React.createContext(null);
let Navigator;
function OneScreen({ children, screenOptions, initialRouteName }) {
  const { state, descriptors, NavigationContent } = nav.useNavigationBuilder(nav.StackRouter, { children, screenOptions, initialRouteName });
  return h(NavigationContent, null, descriptors[state.routes[state.index].key].render());
}
function ScreenBody({ navigation, route }) {
  return React.useContext(Current)({ navigation, route });
}

function Navigation({ children, route }) {
  const inside = React.useContext(nav.NavigationContainerRefContext);
  if (inside) return children;
  Navigator ||= nav.createNavigatorFactory(OneScreen)();
  const known = params.get("pv-export") && params.get("pv-export") !== "default" ? params.get("pv-export") : "Preview";
  return h(
    nav.NavigationContainer,
    { documentTitle: { enabled: false }, onUnhandledAction: (a) => report("event", a.type.toLowerCase(), [a.payload || {}]) },
    h(Navigator.Navigator, null, h(Navigator.Screen, { name: route.name || known, component: ScreenBody, initialParams: route.params || {} })),
  );
}

function Store({ children }) {
  const inside = React.useContext(redux.ReactReduxContext);
  const store = React.useMemo(() => ({ getState: () => ({}), subscribe: () => () => {}, dispatch: (a) => (report("event", "dispatch", [a]), a), replaceReducer() {} }), []);
  return inside ? children : h(redux.Provider, { store, stabilityCheck: "never", identityFunctionCheck: "never" }, children);
}

function Form({ children }) {
  const inside = forms.useFormContext();
  const form = forms.useForm();
  return inside ? children : h(forms.FormProvider, form, children);
}

function Bars({ children }) {
  let node = children;
  if (elements && elements.HeaderHeightContext) node = h(elements.HeaderHeightContext.Provider, { value: insets.top + (android ? 56 : 44) }, node);
  if (tabs && tabs.BottomTabBarHeightContext) node = h(tabs.BottomTabBarHeightContext.Provider, { value: 49 + insets.bottom }, node);
  return node;
}

function Frame({ render, route }) {
  let node;
  if (nav && nav.createNavigatorFactory && nav.StackRouter) {
    node = h(Current.Provider, { value: render }, h(Navigation, { route }, h(Fallback, null)));
  } else {
    node = render({});
  }
  if (forms && forms.useFormContext && forms.FormProvider) node = h(Form, null, node);
  if (redux && redux.ReactReduxContext) node = h(Store, null, node);
  if (area && area.SafeAreaInsetsContext && area.SafeAreaFrameContext) node = h(SafeArea, null, node);
  node = h(Bars, null, node);
  if (gestures && gestures.GestureHandlerRootView) node = h(gestures.GestureHandlerRootView, { style: { flex: 1 } }, node);
  return h(View, { style: { flex: 1, minHeight: "var(--pv-height, 100vh)" } }, node);
}

function Fallback() {
  return React.useContext(Current)({});
}

exports.frame = (render, route, onReport) => {
  report = onReport;
  return h(Frame, { render, route: route || {} });
};
