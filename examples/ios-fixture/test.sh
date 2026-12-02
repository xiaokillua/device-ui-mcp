#!/usr/bin/env bash
set -euo pipefail
root="$RUNNER_TEMP/native-apple"
mkdir -p "$root/Records.app"
export APPIUM_HOME="$root/appium-home"
xcodebuild -version
sim=$(xcrun simctl list devices available -j | jq -er --arg model "${NATIVE_SIM_MODEL:-iPhone 17}" '
  [.devices | to_entries[] | select(.key | contains("SimRuntime.iOS-")) |
   .key as $os | .value[] | select(.name == $model and .isAvailable == true) | {os:$os, name, udid}] |
   sort_by(.os | split("iOS-")[1] | split("-") | map(tonumber)) | last | select(. != null)')
export NATIVE_UDID
NATIVE_UDID=$(jq -r .udid <<<"$sim")
jq '{os,name}' <<<"$sim"
server=
wda=
cleanup() {
  if [[ -n "$server" ]]; then kill "$server" 2>/dev/null || true; fi
  if [[ -n "$wda" ]]; then kill "$wda" 2>/dev/null || true; fi
  xcrun simctl shutdown "$NATIVE_UDID" || true
}
trap cleanup EXIT
xcrun simctl boot "$NATIVE_UDID"
xcrun simctl bootstatus "$NATIVE_UDID" -b
sdk=$(xcrun --sdk iphonesimulator --show-sdk-path)
xcrun --sdk iphonesimulator clang -target "$(uname -m)-apple-ios18.0-simulator" -isysroot "$sdk" \
  -fobjc-arc -framework UIKit -framework Foundation examples/ios-fixture/main.m -o "$root/Records.app/Records"
cp examples/ios-fixture/Info.plist "$root/Records.app/Info.plist"
codesign --force --sign - "$root/Records.app"
xcrun simctl install "$NATIVE_UDID" "$root/Records.app"
npm install --no-audit --no-fund --prefix "$root/tools" appium@4.0.2
appium="$root/tools/node_modules/.bin/appium"
"$appium" driver install --source=npm appium-xcuitest-driver@13.8.5
project=$(find "$APPIUM_HOME" -type d -name WebDriverAgent.xcodeproj -print -quit)
test -n "$project"
xcodebuild -quiet -project "$project" -scheme WebDriverAgentRunner -destination "id=$NATIVE_UDID" \
  -derivedDataPath "$root/wda" build-for-testing CODE_SIGNING_ALLOWED=NO
xcodebuild -quiet -project "$project" -scheme WebDriverAgentRunner -destination "id=$NATIVE_UDID" \
  -parallel-testing-enabled NO -derivedDataPath "$root/wda" test-without-building > "$root/wda.log" 2>&1 &
wda=$!
ready=false
for i in {1..150}; do
  if curl -fsS --max-time 3 http://127.0.0.1:8100/status 2>/dev/null | jq -e '.value.ready == true' >/dev/null; then ready=true; break; fi
  if ! kill -0 "$wda" 2>/dev/null; then break; fi
  sleep 2
done
if [[ "$ready" != true ]]; then tail -50 "$root/wda.log"; exit 1; fi
echo 'WebDriverAgent ready on the selected simulator'
caps='{"appium:webDriverAgentUrl":"http://127.0.0.1:8100","appium:isHeadless":true}'
"$appium" --address 127.0.0.1 --port 4723 --default-capabilities "$caps" > "$root/appium.log" 2>&1 &
server=$!
ready=false
for i in {1..30}; do
  if curl -fs --max-time 3 http://127.0.0.1:4723/status | jq -e '.value.ready == true' >/dev/null; then ready=true; break; fi
  if ! kill -0 "$server" 2>/dev/null; then break; fi
  sleep 1
done
if [[ "$ready" != true ]]; then echo 'Appium did not become ready; form test not started.' >&2; tail -40 "$root/appium.log"; exit 1; fi
export DEVICE_UI_NATIVE=ios NATIVE_CLI="$root/device-ui-mcp"
go build -o "$NATIVE_CLI" ./cmd/device-ui-mcp
if ! go test ./internal/protocol -run '^TestHostedNativeForm$' -v -count=1 -timeout 4m; then
  tail -60 "$root/appium.log"
  exit 1
fi
