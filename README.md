# Quiz Night

Quiz Night is a portable game show for a room full of friends. The idea is to run one executable on a laptop, put the board on a TV and let everyone join from a phone browser by scanning a QR code.

The host will be able to choose a single board or a full game with a double round and a final wager. The plan includes customizable categories, optional OpenAI-generated clues, phone buzzers, live scoring and a private host remote. Once the clues are ready, the game should run over local Wi-Fi without internet access.

## Run on Windows

Download the **QuizNight-windows-x64** artifact from a successful **Portable Windows build** in GitHub Actions. Extract the ZIP and double-click `QuizNight.exe` on a Windows x64 laptop. You can run it from a USB drive without installing Node or Go.

1. Connect the laptop and phones to the same trusted Wi-Fi network. Allow Quiz Night through Windows Firewall on private networks.
2. Keep the console open. If the host screen doesn't open automatically, visit the address printed in the console on the laptop.
3. To host from a phone, choose **Pair host phone** before sharing your screen. Scan the private QR code within two minutes. Once your phone shows the roster and the laptop switches to the public lobby, mirror the laptop to the TV. To host from the laptop instead, choose **Open TV display** and share only that window.
4. Players scan the QR code or enter the displayed address, choose a unique name and tap **Test buzzer**. A player can reconnect in the same browser while the server is running.
5. **Start game** locks the roster. New players can no longer join. Press Ctrl+C in the console to end the session.

The host phone reconnects in the same browser. If you lose the phone or want to switch devices, stop mirroring and choose **Take over** on the laptop. This revokes the old remote and lets you pair a replacement without restarting.

If phones cannot connect, check that the selected address belongs to the laptop's Wi-Fi adapter. Choose it before pairing or letting players join. Guest networks may block communication between devices. Try a shared hotspot instead.

## Build on Linux

Use Node.js 24 or 26 with npm, Go 1.26 and GNU Make. From the repository root:

```sh
npm --prefix react-quiz ci
make build windows
```

If Go is installed with mise but isn't on PATH, use `mise exec go@1.26 -- make build windows`.

- `make build` produces `bin/quiz-night` for Linux.
- `make windows` produces `bin/QuizNight.exe` for Windows x64.

Run `./bin/quiz-night` to start hosting. Use `-no-browser` to print the address without opening it. Rebuild after UI changes to embed the new frontend.
