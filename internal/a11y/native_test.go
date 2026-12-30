package a11y

import "testing"

func TestNativeRules(t *testing.T) {
	src := `import { Pressable, Text, Image, TextInput as Field, TouchableOpacity } from 'react-native';
export const A = () => (
  <>
    <Pressable onPress={go}><Text>Go</Text></Pressable>
    <Pressable accessibilityRole="button" onPress={() => go()}><CloseIcon /></Pressable>
    <Pressable accessibilityRole="button" accessibilityLabel="Close" onPress={go}><CloseIcon /></Pressable>
    <TouchableOpacity accessibilityRole="button" onPress={go}>{children}</TouchableOpacity>
    <TouchableOpacity accessible={false} onPress={go}><CloseIcon /></TouchableOpacity>
    <Pressable accessibilityRole="checkbox" accessibilityLabel="Agree" onPress={go}></Pressable>
    <Pressable accessibilityRole="checkbox" accessibilityState={{ checked: on }} accessibilityLabel="Agree" onPress={go}></Pressable>
    <Pressable accessibilityRole="knob" accessibilityLabel="Turn" onPress={go}></Pressable>
    <Field placeholder="Email" />
    <Field accessibilityLabel="Email" />
    <Image source={a} />
    <Image source={a} accessible={false} />
    <Pressable {...props} onPress={go}><CloseIcon /></Pressable>
  </>
);
`
	want := "native-press-role native-press-name native-state native-role-unknown native-input-label native-image-label"
	if got := rules(Check("a.tsx", "", src)); got != want {
		t.Errorf("got  %s\nwant %s", got, want)
	}
	if got := rules(Check("a.tsx", "", "import { Pressable } from 'other';\nexport const A = () => <Pressable onPress={go} />;\n")); got != "" {
		t.Errorf("another library's component was checked: %s", got)
	}
}
