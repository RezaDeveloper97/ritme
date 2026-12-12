#!/usr/bin/env bash
# Adds Ritme's native side to a Bubblewrap TWA project — its own notification channel (no push service: a poll on
# two timers, JobScheduler jobs and an alarm chain, plus a "poll now" screen the web app can start) and the
# first-launch steps (FirstRun): copies java/ into the app, wires LauncherActivity and the manifest, and writes
# NativeConfig (the site host and the API it polls).
#
#   twa-native/apply.sh <twa project dir>      # e.g. twa  or  twa/beta
#   PAY_CHANNEL=bazaar twa-native/apply.sh twa # a store build: its purchases go through that store's payment service
#
# Idempotent, and it brings a project patched by an earlier version of this script up to date; run it after every
# `bubblewrap update` (twa/patch-app.sh does). Each piece is added only when missing, and a missing anchor stops the
# script instead of leaving the app half wired. The API base is taken from the
# project's host: the production web host has its API on another host, every other environment serves /api itself.
# Override with API_BASE=https://… when that is not true.
#
# PAY_CHANNEL is the build's payment channel (empty = the default: direct download, pays like the web app). The app
# only passes it to the web app in the launch URL; the API maps it to a provider (PAYMENT_CHANNELS). Building one
# APK per channel is twa-native/build.sh.
#
# The myket channel is the one build that also buys natively: Myket's billing SDK, the purchase screen
# (java-myket/MyketPayActivity), its manifest entry and shrinker rules are added for PAY_CHANNEL=myket and taken out
# again for every other channel, so no other build carries Myket's code or permission. The app's Myket public key is
# twa-native/myket-public-key.txt (public, not a secret).
set -euo pipefail
HERE="$(cd "$(dirname "$0")" && pwd)"
PROJECT="$(cd "${1:?usage: apply.sh <twa project dir>}" && pwd)"
python3 - "$HERE" "$PROJECT" "${API_BASE:-}" "${PAY_CHANNEL:-}" <<'PY'
import json, pathlib, re, shutil, sys
here, project, api, pay_channel = pathlib.Path(sys.argv[1]), pathlib.Path(sys.argv[2]), sys.argv[3], sys.argv[4]
assert re.fullmatch(r'[a-z0-9_-]{0,32}', pay_channel), f'PAY_CHANNEL {pay_channel!r}: lower-case letters, digits, _ and - only'
manifest = json.loads((project / 'twa-manifest.json').read_text())
host, package = manifest['host'], manifest['packageId']
if not api:
    api = 'https://api.ritme.app' if host == 'web.ritme.app' else f'https://{host}'
src = project / 'app/src/main/java' / pathlib.Path(*package.split('.'))
for f in sorted((here / 'java').glob('*.java')):
    shutil.copyfile(f, src / f.name)
myket = pay_channel == 'myket'
for f in sorted((here / 'java-myket').glob('*.java')):
    if myket:
        shutil.copyfile(f, src / f.name)
    else:
        (src / f.name).unlink(missing_ok=True)
myket_key = ''.join((here / 'myket-public-key.txt').read_text().split()) if myket else ''
assert not myket or re.fullmatch(r'[A-Za-z0-9+/=]{100,}', myket_key), 'twa-native/myket-public-key.txt is not a base64 key'
(src / 'NativeConfig.java').write_text(
    f'package {package};\n\n/** Written by twa-native/apply.sh. */\nfinal class NativeConfig {{\n'
    f'    static final String HOST = "{host}";\n    static final String API_BASE = "{api.rstrip("/")}";\n'
    f'    /** The build\'s payment channel ("" = default). */\n    static final String PAY_CHANNEL = "{pay_channel}";\n'
    f'    /** The app\'s Myket billing public key (the myket build only). */\n    static final String MYKET_KEY = "{myket_key}";\n\n'
    f'    private NativeConfig() {{}}\n}}\n')

p = src / 'LauncherActivity.java'
s = p.read_text()
if 'NativeChannel.start' not in s:
    assert '        super.onCreate(savedInstanceState);\n' in s, 'LauncherActivity.onCreate changed shape'
    s = s.replace('        super.onCreate(savedInstanceState);\n',
                  '        super.onCreate(savedInstanceState);\n        NativeChannel.start(this);\n', 1)
if 'NativeChannel.withToken' not in s:
    assert '        return uri;\n' in s, 'LauncherActivity.getLaunchingUrl changed shape'
    s = s.replace('        return uri;\n', '        return NativeChannel.withToken(this, uri);\n', 1)

# First launch: put FirstRun's steps and open the web app after the last one.
START = '        FirstRun.start(this, this::launchTwa);\n'
OLD_START = '        if (!FirstRun.ask(this)) launchTwa();\n'  # the one-question FirstRun
if START not in s:
    if OLD_START in s:
        s = s.replace(OLD_START, START, 1)
    else:
        assert '        NativeChannel.start(this);\n' in s, 'LauncherActivity.onCreate changed shape'
        s = s.replace('        NativeChannel.start(this);\n', '        NativeChannel.start(this);\n' + START, 1)
assert 'FirstRun.ask(' not in s, 'LauncherActivity still calls the old FirstRun.ask'

# The launcher's hooks FirstRun needs, kept between two marker lines so a later version can rewrite them whole.
BEGIN = '    // twa-native hooks: written by twa-native/apply.sh, do not edit\n'
END = '    // twa-native hooks end\n'
HOOKS = BEGIN + (
    '    @Override\n    protected boolean shouldLaunchImmediately() {\n'
    '        return !FirstRun.pending(this);\n    }\n\n'
    '    @Override\n    public void onRequestPermissionsResult(int requestCode, String[] permissions, int[] grantResults) {\n'
    '        super.onRequestPermissionsResult(requestCode, permissions, grantResults);\n'
    '        FirstRun.onPermissionResult(this, requestCode);\n    }\n\n'
    '    @Override\n    protected void onActivityResult(int requestCode, int resultCode, android.content.Intent data) {\n'
    '        super.onActivityResult(requestCode, resultCode, data);\n'
    '        FirstRun.onActivityResult(this, requestCode);\n    }\n\n'
    '    @Override\n    protected void onRestart() {\n'
    '        super.onRestart();\n'
    '        FirstRun.onRestart(this);\n    }\n\n'
    '    @Override\n    protected void onDestroy() {\n'
    '        FirstRun.onDestroy(this);\n'
    '        super.onDestroy();\n    }\n') + END
OLD_HOOKS = (  # the one-question FirstRun
    '    @Override\n    protected boolean shouldLaunchImmediately() {\n'
    '        return !FirstRun.pending(this);\n    }\n\n'
    '    @Override\n    public void onRequestPermissionsResult(int requestCode, String[] permissions, int[] grantResults) {\n'
    '        super.onRequestPermissionsResult(requestCode, permissions, grantResults);\n'
    '        if (FirstRun.answered(requestCode)) launchTwa();\n    }\n')
ANCHOR = '    @Override\n    protected Uri getLaunchingUrl()'
if BEGIN in s:
    assert s.count(BEGIN) == 1 and s.count(END) == 1 and s.index(BEGIN) < s.index(END), \
        'LauncherActivity: broken twa-native hook markers'
    s = s[:s.index(BEGIN)] + HOOKS + s[s.index(END) + len(END):]
elif OLD_HOOKS in s:
    s = s.replace(OLD_HOOKS, HOOKS, 1)
else:
    assert ANCHOR in s, 'LauncherActivity.getLaunchingUrl changed shape'
    s = s.replace(ANCHOR, HOOKS + '\n' + ANCHOR, 1)
for name in ('shouldLaunchImmediately()', 'onRequestPermissionsResult(', 'onActivityResult(', 'onRestart()', 'onDestroy()'):
    assert s.count(' ' + name) == 1, f'LauncherActivity: {name} is also defined outside the twa-native hooks'
assert 'FirstRun.answered(' not in s, 'LauncherActivity still calls the old FirstRun.answered'
p.write_text(s)

p = project / 'app/src/main/AndroidManifest.xml'
s = p.read_text()
assert '    <application\n' in s and '    </application>' in s, 'AndroidManifest.xml changed shape'
# ACCESS_NETWORK_STATE: a job that asks for a network cannot be scheduled without it (SecurityException at launch).
# REQUEST_IGNORE_BATTERY_OPTIMIZATIONS: FirstRun's battery step.
perms = ''.join(f'    <uses-permission android:name="android.permission.{n}"/>\n' for n in
                ('INTERNET', 'ACCESS_NETWORK_STATE', 'RECEIVE_BOOT_COMPLETED', 'SCHEDULE_EXACT_ALARM',
                 'REQUEST_IGNORE_BATTERY_OPTIMIZATIONS')
                if f'permission.{n}"' not in s)
s = s.replace('    <application\n', perms + '    <application\n', 1)
# The app's own components, each added when missing (a project patched by an earlier version has the first two).
components = (
    ('.PollJobService',
     '        <service android:name=".PollJobService"\n'
     '            android:permission="android.permission.BIND_JOB_SERVICE"\n'
     '            android:exported="false" />\n'),
    ('.ReminderReceiver',
     '        <receiver android:name=".ReminderReceiver" android:exported="false" />\n'),
    ('.PollReceiver',
     '        <receiver android:name=".PollReceiver" android:exported="false" />\n'),
    ('.BootReceiver',
     '        <receiver android:name=".BootReceiver" android:exported="false">\n'
     '            <intent-filter>\n'
     '                <action android:name="android.intent.action.BOOT_COMPLETED" />\n'
     '                <action android:name="android.intent.action.MY_PACKAGE_REPLACED" />\n'
     '            </intent-filter>\n'
     '        </receiver>\n'),
    # Started by the web app: intent://poll#Intent;scheme=ritme-native;package=<packageId>;end
    ('.PokeActivity',
     '        <activity android:name=".PokeActivity"\n'
     '            android:theme="@android:style/Theme.NoDisplay"\n'
     '            android:excludeFromRecents="true"\n'
     '            android:noHistory="true"\n'
     '            android:exported="true">\n'
     '            <intent-filter>\n'
     '                <action android:name="android.intent.action.VIEW" />\n'
     '                <category android:name="android.intent.category.DEFAULT" />\n'
     '                <category android:name="android.intent.category.BROWSABLE" />\n'
     '                <data android:scheme="ritme-native" android:host="poll" />\n'
     '            </intent-filter>\n'
     '        </activity>\n'),
)
added = ''.join(xml for name, xml in components if f'android:name="{name}"' not in s)
s = s.replace('    </application>', added + '    </application>', 1)
for name, _ in components:
    assert s.count(f'android:name="{name}"') == 1, f'AndroidManifest.xml: {name} is declared {s.count(name)} times'

# The myket build only: a block between two markers, written when the channel is myket and removed otherwise.
def block(text, begin, end, body, anchor):
    if begin in text:
        assert text.count(begin) == 1 and text.count(end) == 1 and text.index(begin) < text.index(end), f'broken {begin} markers'
        text = text[:text.index(begin)] + text[text.index(end) + len(end):]
    if body is None:
        return text
    if anchor is None:
        return text.rstrip('\n') + '\n' + begin + body + end
    assert anchor in text, f'missing anchor for {begin}'
    return text.replace(anchor, begin + body + end + anchor, 1)

# Started by the API's launch hop: intent://pay?sku&ref&cb#Intent;scheme=ritme-native;package=<packageId>;end
s = block(s, '        <!-- twa-native myket -->\n', '        <!-- twa-native myket end -->\n', (
    '        <activity android:name=".MyketPayActivity"\n'
    '            android:theme="@android:style/Theme.Translucent.NoTitleBar"\n'
    '            android:excludeFromRecents="true"\n'
    '            android:exported="true">\n'
    '            <intent-filter>\n'
    '                <action android:name="android.intent.action.VIEW" />\n'
    '                <category android:name="android.intent.category.DEFAULT" />\n'
    '                <category android:name="android.intent.category.BROWSABLE" />\n'
    '                <data android:scheme="ritme-native" android:host="pay" />\n'
    '            </intent-filter>\n'
    '        </activity>\n') if myket else None, '    </application>')
p.write_text(s)

p = project / 'app/build.gradle'
p.write_text(block(p.read_text(), '// twa-native myket\n', '// twa-native myket end\n', (
    'android {\n    defaultConfig {\n'
    "        manifestPlaceholders += [marketApplicationId: 'ir.mservices.market',\n"
    "                                 marketBindAddress: 'ir.mservices.market.InAppBillingService.BIND',\n"
    "                                 marketPermission: 'ir.mservices.market.BILLING']\n"
    '    }\n'
    # two of the SDK's dependencies ship the same multi-release manifest
    "    packagingOptions {\n        resources {\n            excludes += ['META-INF/versions/9/OSGI-INF/MANIFEST.MF']\n        }\n    }\n"
    '}\n'
    "dependencies {\n    implementation 'ir.myket:billing:2.3'\n}\n") if myket else None, None))

p = project / 'app/proguard-rules.pro'
rules = block(p.read_text() if p.exists() else '', '# twa-native myket\n', '# twa-native myket end\n', (
    '-keep class ir.myket.billingclient.** { *; }\n'
    '-keep interface ir.myket.billingclient.** { *; }\n'
    '-keep class com.android.vending.billing.** { *; }\n'
    '-keepclassmembers class ir.myket.billingclient.util.** { public <fields>; public <methods>; }\n') if myket else None, None)
if rules.strip():
    p.write_text(rules)
else:
    p.unlink(missing_ok=True)
print(f'native channel applied: {project.name} host={host} api={api} pay_channel={pay_channel or "(default)"}')
PY
