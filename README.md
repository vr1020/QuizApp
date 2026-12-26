# Quiz Night

Quiz Night is a portable game show for a room full of friends. The idea is to run one executable on a laptop, put the board on a TV and let everyone join from a phone browser by scanning a QR code.

Play a single board or a full game with Double Jeopardy and Final Jeopardy. Customize the boards, buzz in from phones and manage live scores from a private host remote. The game runs over local Wi-Fi without internet access. Generating board categories and clues with OpenAI is optional and requires an internet connection.

## Run on Windows

Download the **QuizNight-windows-x64** artifact from a successful **Portable Windows build** in GitHub Actions. Extract the ZIP and double-click `QuizNight.exe` on a Windows x64 laptop. You can run it from a USB drive without installing Node or Go.

1. Connect the laptop and phones to the same trusted Wi-Fi network. Allow Quiz Night through Windows Firewall on private networks.
2. Keep the console open. If the host screen doesn't open automatically, visit the address printed in the console on the laptop.
3. A new game defaults to **Full**, with both boards and Final Jeopardy. Choose **Quick** for one board. Use the sample clues or open **Edit boards** on the laptop before pairing. Select a category, edit the clues and answers, then choose **Apply changes**. Edits last for the current session.
4. To host from a phone, choose **Pair host phone** before sharing your screen. Scan the private QR code within two minutes. Once your phone shows the roster and the laptop switches to the public lobby, mirror the laptop to the TV. To host from the laptop instead, choose **Open TV display** and share only that window.
5. Players scan the QR code or enter the displayed address, choose a unique name and tap **Test buzzer**. A player can reconnect in the same browser while the server is running.
6. **Start game** locks the roster. New players can no longer join. Press Ctrl+C in the console to end the session.

The host phone reconnects in the same browser. If you lose the phone or want to switch devices, stop mirroring and choose **Take over** on the laptop. This revokes the old remote and lets you pair a replacement without restarting.

Click **Enable sound** on the browser screen you want to hear through the laptop or TV. The first click plays a test sound. Use **Mute sound** on that screen to turn effects off. The phones stay silent.

If Quiz Night closes mid-game, relaunch it on the same laptop to resume the active session. Players and the host phone can reconnect on the same Wi-Fi if the laptop address has stayed the same. An expired Final Jeopardy timer locks the last saved responses. **Start new game** on the laptop clears the active session and returns to the lobby.

If phones cannot connect, check that the selected address belongs to the laptop's Wi-Fi adapter. Choose it before pairing or letting players join. Guest networks may block communication between devices. Try a shared hotspot instead.

## Generate categories and clues

Open **Edit boards** on the laptop before pairing a host phone. Under **AI generator**, enter your Quiz Night access token. The generator URL is prefilled and can be changed if you deploy your own [generator service](generator/README.md). The OpenAI key stays on the service. Quiz Night keeps the access token for the current session.

To start from scratch, choose **Start with blank boards**, then name any categories you want to provide yourself. Set the difficulty and any optional instructions before generating. These settings apply to all newly generated categories and clues, including Final Jeopardy and the tiebreakers. **Generate the rest** fills empty category slots. After reviewing the category names, choose **Generate missing clues** to fill empty clues, or **Regenerate all clues** to replace existing clues while keeping the category names. Review the generated content before choosing **Apply changes**.

With an updated generator service, turn on **Check clue facts online** to include a reference search with each clue request. This adds OpenAI web search charges. Review the links for the latest generated clues in the editor.

## Save and load a game

In **Edit boards**, review the clues and choose **Save game file**. Your browser downloads a `.quiznight.json` file. Save or copy it beside `QuizNight.exe` on a USB drive if you want to take it to another laptop. You can still apply and play the board in the current session.

On the laptop lobby, choose **Load game file** before pairing the host phone or starting the game. Quiz Night loads the categories and answers and selects the saved Quick or Full format. You can edit the loaded board or start playing without an internet connection or a generator token. Game files include the answer key and are intended for the host.

## Hosting a round

Select the square called by the player in control. Read the clue, tap **Ready to buzz** and judge the first player's spoken answer. After a miss, reopen buzzing for the remaining players or reveal the answer. On a Daily Double, the selecting player locks a wager on their phone before the clue appears. Only that player answers.

Use **Undo last ruling** before reopening buzzing or choosing another clue. Once the answer has been revealed, changing the ruling won't reopen buzzing. Use **Adjust a score** to add or subtract dollars between clues or at the standings.

## Final Jeopardy and ties

In a Full game, players with positive scores can privately wager any whole-dollar amount from $0 up to their score. Choose **Lock wagers and show clue** to start the 30-second timer. Missing wagers default to $0. Responses save automatically as players type and lock when time expires.

Choose **Reveal first response**, then judge each answer in order from lowest to highest pre-final score. Each ruling reveals the wager and updated total. Blank responses count as incorrect. Full games with no eligible players skip Final Jeopardy.

If the highest score is tied at the end of either game format, only the tied players can buzz on the sudden-death clues. The first correct answer wins and scores stay the same. If nobody answers correctly after three clues, the tied players share the win.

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
