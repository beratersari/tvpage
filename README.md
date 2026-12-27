English · [Türkçe](README.tr.md)

# tvpage

A page that opens an Android TV screen from a phone or a computer on the same network. The page runs on the television. After setup, the computer does not need to stay on.

When the television fully powers off and back on, a small boot app starts the page again. The address is `http://odam2.local:8080`. The page has no password. The network password is enough.

## Parts

`tvpage` is the Go server. It runs on the television as the shell user. It serves the page and the `/ws` picture on `0.0.0.0:8080`. The picture is the H.264 stream from the official scrcpy 5.2 server, remuxed to fMP4 for the browser. There is no audio.

`page.html` is the page. It is embedded in the server.

`cmd/kick` is a small client that connects to the television's own debugging port. The boot app runs it under the name `libkick.so`.

`boot/` is the `com.odam2.boot` package, written in Smali. On boot it turns on wireless debugging and starts the page when the page is not already running.

The official scrcpy server jar is not in this repository. On the device it is at `/data/local/tmp/scrcpy-server.jar`. The version argument must be exactly `5.2`.

## The page

The phone and the computer open the same page and behave differently.

On a phone, a finger moves the white arrow over the picture. The arrow is on the phone's picture, not on the television glass. A short tap clicks the tip of the arrow. A press and drag is one swipe. A two-finger vertical scroll swipes where the arrow is.

On a computer, the operating system's pointer is used. A click hits the point under the pointer on the picture. A drag is one swipe. The wheel, or a trackpad scroll, swipes where the pointer is. Moving the pointer sends no command while no button is held.

The keyboard sends text when a text field is selected on the television. Enter, Backspace, Tab, Escape, and the arrow keys are key events. `ş ğ ö ü ı` have no key on the television's virtual keyboard. `ç` does. An unmapped letter is sent by itself so it does not drop the letter next to it.

The buttons under the picture are back, home, volume, and the directions.

## Boot

`com.odam2.boot` listens for the boot broadcast. Its foreground service sets `adb_enabled` and `adb_wifi_enabled` to 1 when that is needed. It never sets either value to 0. It then connects to the debugging port on `127.0.0.1` with its own key and runs the shell command.

If `tvpage` is already running, the command leaves it alone. If it is not, the command starts `/data/local/tmp/tvpage`. The result is written to `/data/local/tmp/odam2-boot.status`.

The app creates its key in its own files directory. The computer's adb key is not placed on the television. The first connection can show a dialog with "Always allow". After that dialog is accepted once, the same key stays authorized.

This set has no TCL boot list. The app uses the standard `BOOT_COMPLETED` path. The package does not receive the boot broadcast until it has been opened once.

## Build

The page and kick live in the same module. Both need 32-bit ARM. An `arm64` binary does not run on this television. CGO is off. PIE is not used.

```sh
CGO_ENABLED=0 GOOS=linux GOARCH=arm GOARM=7 go build -trimpath -ldflags '-s -w' -o tvpage-arm .
CGO_ENABLED=0 GOOS=linux GOARCH=arm GOARM=7 go build -trimpath -ldflags '-s -w' -o boot/lib/armeabi-v7a/libkick.so ./cmd/kick
go test ./...
```

The boot package is built with apktool from the `boot/` directory. `libkick.so` is stored in the package uncompressed and is extracted with a `lib` name, because the app directory is often not executable and the extracted native-library directory is.

Sign the package with the same signature as the app that is already installed. The keystore is not in this git repository. A different signature cannot replace the installed app. Uninstalling the app also removes the adb key inside it, and the permission dialog comes back.

`WRITE_SECURE_SETTINGS` is granted from the shell after install:

```sh
adb shell pm grant com.odam2.boot android.permission.WRITE_SECURE_SETTINGS
adb shell am start -n com.odam2.boot/.Main
```

## What was checked

A full Android reboot was tried. Shortly after the network came back, the boot app turned on wireless debugging, connected to `127.0.0.1:5555` with the saved key, and started the page. A new permission dialog did not appear. `http://odam2.local:8080` answered.

On that boot the TLS port was empty. Plain port 5555 was used. The TLS code remains in the client and speaks only to a loopback address. That path was not tried live on this device.

A remote that only puts the screen to sleep may not send a boot broadcast. The path worked when the set fully shut down and Android started again.

## While the screen is off

While the set stays plugged in, the page stays up. If the remote turns the screen off, the television's processor does not go to sleep. The same address still opens. The **Televizyon aç/kapa** button turns the screen off when it is on, and on when it is off. The page stays up either way.

Pulling the plug stops everything. If plugging it back in makes the television start Android again, the boot app brings the page back. That return was tried with a full reboot. An unplug follows the same path when the television is set to turn on when mains power returns.

## Limits

Anyone on the same network as the television can open the page. There is no password on purpose.

Wireless debugging is turned on again at every boot. A computer that was already allowed on this network can connect again.

An ordinary app cannot capture the screen. `tvpage` has to keep running as the shell user.

The bootloader stays locked. Unlocking it can wipe the television and break it.
