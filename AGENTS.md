English · [Türkçe](AGENTS.tr.md)

# Agent notes

This repository is public. Do not put personal information, a network address, a MAC, a computer name, an account, a password, a key, or a keystore in it. Do not write those into the log or into chat either.

The installed app is signed outside this repository: `~/Library/Application Support/tvpage/odam2-boot.keystore` and the `odam2-boot.pass` file beside it. Do not print the password. Do not copy the keystore into the repository. Sign updates with this key. A new key does not replace the installed package. Uninstalling also deletes the adb key inside the app.

## Television

The device is 32-bit ARM. `GOARCH=arm GOARM=7 CGO_ENABLED=0`. Do not build a PIE binary. An `arm64` binary does not run.

`tvpage` runs as the shell user at `/data/local/tmp/tvpage`. Only that user can capture the screen. An app UID cannot capture the screen through `app_process`. Do not kill a running `tvpage` process. The start command is guarded with `pidof`.

The scrcpy jar is at `/data/local/tmp/scrcpy-server.jar`. It is the official 5.2 server. The first argument stays exactly `5.2`. `cleanup=false`. Do not replace the jar.

`adb_enabled` and `adb_wifi_enabled` are written only as 1, never as 0. Do not restart `adbd`. Do not run `adb tcpip`. `persist.adb.tcp.port` does not stick on this set. There is no `service call adb`. Do not clear the debugging keys. Clearing them disconnects the computer.

Do not put the computer's `~/.android/adbkey` private key on the television. `kick` creates its own key in the app's files directory. Do not point `-key` at the computer's key on the television.

In TLS, `InsecureSkipVerify` stays on only after both checks say the address is loopback. Do not open TLS to anywhere else. The server certificate CN must be `Adb`. The client certificate is sent on every request. adb's CA list is not a real issuer name.

ADB signature: the server's 20-byte token is already the SHA-1 digest. Do not run `sha1.Sum` on it again. `rsa.SignPKCS1v15` signs the token itself with `crypto.SHA1`. SHA-1 here is for adb's `RSA_verify(NID_sha1)` check, not for a password.

Do not dismiss the permission dialog from code, and do not inject a key or a tap. The user taps "Always allow". Do not kill the client while that dialog is open. The wait is long for that reason.

The boot service tries at most two connections and waits about fifteen minutes. With no port, it looks every three seconds. It writes settings at most once every thirty seconds.

The `libkick.so` name has to start with `lib`. It is executed from `nativeLibraryDir`. It is packed uncompressed.

The TCL `AppBootPolicy` provider is not on this set. Do not write to that provider. `appops AUTO_START` is not there either.

`WRITE_SECURE_SETTINGS` is granted only with `pm grant`. Do not bypass it with root or the bootloader.

The boot broadcast does not arrive until the package has been started once. `stopped` has to clear. Do not reboot unless the user asks. Starting it interrupts what is on screen.

Do not write factory partitions. Do not lower `ip_unprivileged_port_start`. Do not enable or reset mDNS offload. `net.hostname` stays empty. The `SO_REUSEPORT` value on this kernel is 15. Do not copy the name from the Linux header.

Do not change the volume. Do not send key 24 or 25 as a test. Do not inject text or taps into the live picture.

`power` sends 223 when the screen is on and 224 when it is off. `wake` is only 224. Key 26 stays off the generic key path. Key 26 can cut power to the board and drop the page. Do not add 223 or 224 to the generic key path either.

The boot service holds the `odam2:host` partial wake lock and does not stop itself. `sleep_timeout` stays -1. Do not shorten `tv_idle_standby_time`. Those two keep the page up when the screen turns off. Pulling the plug still kills the process. When the plug comes back, the boot broadcast starts the page.

## Page

Do not add a password. The user said the network password is enough. The origin must match the request's `Host`. Another origin cannot open `/ws`.

Allowed keys: 3, 4, 19, 20, 21, 22, 23, 24, 25, 61, 66, 67. There is no 112. Shell commands are not free-form. `input` goes out only as `tap`, `swipe`, `keyevent`, and `text`.

The phone path is a relative cursor. A fine pointer (`mouse` and `pen`, including a trackpad) is an absolute point. Do not merge these two paths. The white arrow is hidden for a fine pointer. A touch adds the class `on` to the arrow, and the arrow shows again.

`mousemove` sends no command while no button is held. On a mouse, only the primary button counts. Ctrl plus the wheel is a browser shortcut and is not swallowed.

Ignore `metaKey`, `Dead`, `Unidentified`, `keyCode` 229, and `isComposing`. Ignore Ctrl unless it is AltGr. One-character keys become `text` through a short buffer. The buffer flushes before a special key.

`ş ğ ö ü ı` are not on the virtual keyboard. Do not join them to an ASCII run. `ç` and `Ç` are on the keyboard.

Picture coordinates are the logical `wm size`. Do not `input tap` with the physical panel size.
