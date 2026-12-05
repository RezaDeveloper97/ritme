#!/usr/bin/env bash
# Builds one signed APK + AAB per payment channel from a Bubblewrap TWA project — the app's "versions": the same
# code, each telling the web app which store it came from so its purchases go through that store's payment service.
#
#   twa-native/build.sh <twa project dir>                 # the default build (direct download: pays like the web app)
#   twa-native/build.sh <twa project dir> bazaar          # the Café Bazaar build (pays through BazaarPay)
#   twa-native/build.sh <twa project dir> default bazaar  # both
#
# A channel is only a name here. Which payment service it uses is the API's PAYMENT_CHANNELS (bazaar:bazaarpay), so a
# new store later is: its provider in backend-go/internal/payments (when the store has its own), one PAYMENT_CHANNELS
# entry, and `twa-native/build.sh <project> <channel>`.
#
# Artifacts land in <project>/dist as <name>-<version>-<code>[-<channel>]-universal.apk and ….aab. The project is
# left on the default channel. Signing credentials come from application/keystore.properties (untracked). To bump
# the version first, run the project's own ./build.sh <x.y.z> once (it regenerates the project), then this script.
set -euo pipefail
HERE="$(cd "$(dirname "$0")" && pwd)"
ROOT="$(cd "$HERE/.." && pwd)"
PROJECT="$(cd "${1:?usage: build.sh <twa project dir> [channel ...]}" && pwd)"
shift
[ $# -gt 0 ] || set -- default

[ -f "$ROOT/application/keystore.properties" ] || { echo "missing $ROOT/application/keystore.properties" >&2; exit 1; }
set -a; . "$ROOT/application/keystore.properties"; set +a
BUBBLEWRAP="$PROJECT/node_modules/.bin/bubblewrap"
[ -x "$BUBBLEWRAP" ] || BUBBLEWRAP="$ROOT/twa/node_modules/.bin/bubblewrap"
[ -x "$BUBBLEWRAP" ] || { echo "bubblewrap not found (npm install in $PROJECT)" >&2; exit 1; }

field() { python3 -c "import json,sys;print(json.load(open(sys.argv[1]))[sys.argv[2]])" "$PROJECT/twa-manifest.json" "$1"; }
V="$(field appVersionName)"; C="$(field appVersionCode)"; HOST="$(field host)"
NAME=ritme; [ "$HOST" = web.ritme.app ] || NAME="ritme-${HOST%%.*}"

# Whatever happens, leave the project on the default channel.
trap 'PAY_CHANNEL="" "$HERE/apply.sh" "$PROJECT" >/dev/null' EXIT

mkdir -p "$PROJECT/dist"
for CHANNEL in "$@"; do
  [ "$CHANNEL" = default ] && CHANNEL=""
  PAY_CHANNEL="$CHANNEL" "$HERE/apply.sh" "$PROJECT"
  (cd "$PROJECT" && BUBBLEWRAP_KEYSTORE_PASSWORD="$storePassword" BUBBLEWRAP_KEY_PASSWORD="$keyPassword" \
    "$BUBBLEWRAP" build --skipPwaValidation)
  OUT="$PROJECT/dist/$NAME-$V-$C${CHANNEL:+-$CHANNEL}"
  cp "$PROJECT/app-release-signed.apk" "$OUT-universal.apk"
  cp "$PROJECT/app-release-bundle.aab" "$OUT.aab"
  echo "built: $OUT-universal.apk"
done
(cd "$PROJECT/dist" && shasum -a 256 "$NAME"-* > SHA256SUMS.txt)
ls -1 "$PROJECT/dist"
