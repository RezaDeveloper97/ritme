#!/usr/bin/env bash
# Adds Ritme's own notification channel (no push service) to a Bubblewrap TWA project: copies java/ into the app,
# wires LauncherActivity and the manifest, and writes NativeConfig (the site host and the API it polls).
#
#   twa-native/apply.sh <twa project dir>      # e.g. twa  or  twa/beta
#
# Idempotent; run it after every `bubblewrap update` (twa/patch-app.sh does). The API base is taken from the
# project's host: the production web host has its API on another host, every other environment serves /api itself.
# Override with API_BASE=https://… when that is not true.
set -euo pipefail
HERE="$(cd "$(dirname "$0")" && pwd)"
PROJECT="$(cd "${1:?usage: apply.sh <twa project dir>}" && pwd)"
python3 - "$HERE" "$PROJECT" "${API_BASE:-}" <<'PY'
import json, pathlib, shutil, sys
here, project, api = pathlib.Path(sys.argv[1]), pathlib.Path(sys.argv[2]), sys.argv[3]
manifest = json.loads((project / 'twa-manifest.json').read_text())
host, package = manifest['host'], manifest['packageId']
if not api:
    api = 'https://api.ritme.app' if host == 'web.ritme.app' else f'https://{host}'
src = project / 'app/src/main/java' / pathlib.Path(*package.split('.'))
for f in sorted((here / 'java').glob('*.java')):
    shutil.copyfile(f, src / f.name)
(src / 'NativeConfig.java').write_text(
    f'package {package};\n\n/** Written by twa-native/apply.sh. */\nfinal class NativeConfig {{\n'
    f'    static final String HOST = "{host}";\n    static final String API_BASE = "{api.rstrip("/")}";\n\n'
    f'    private NativeConfig() {{}}\n}}\n')

p = src / 'LauncherActivity.java'
s = p.read_text()
if 'NativeChannel.start' not in s:
    s = s.replace('        super.onCreate(savedInstanceState);\n',
                  '        super.onCreate(savedInstanceState);\n        NativeChannel.start(this);\n', 1)
if 'NativeChannel.withToken' not in s:
    assert '        return uri;\n' in s, 'LauncherActivity.getLaunchingUrl changed shape'
    s = s.replace('        return uri;\n', '        return NativeChannel.withToken(this, uri);\n', 1)
p.write_text(s)

p = project / 'app/src/main/AndroidManifest.xml'
s = p.read_text()
# ACCESS_NETWORK_STATE: a job that asks for a network cannot be scheduled without it (SecurityException at launch).
perms = ''.join(f'    <uses-permission android:name="android.permission.{n}"/>\n' for n in
                ('INTERNET', 'ACCESS_NETWORK_STATE', 'RECEIVE_BOOT_COMPLETED', 'SCHEDULE_EXACT_ALARM')
                if f'permission.{n}"' not in s)
s = s.replace('    <application\n', perms + '    <application\n', 1)
if 'PollJobService' not in s:
    s = s.replace('    </application>',
                  '        <service android:name=".PollJobService"\n'
                  '            android:permission="android.permission.BIND_JOB_SERVICE"\n'
                  '            android:exported="false" />\n'
                  '        <receiver android:name=".ReminderReceiver" android:exported="false" />\n'
                  '    </application>', 1)
p.write_text(s)
print(f'native channel applied: {project.name} host={host} api={api}')
PY
