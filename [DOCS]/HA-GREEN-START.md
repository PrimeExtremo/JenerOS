# Try JenerOS on the Home Assistant Green

**This is an experiment.** See [what is proven](#what-is-proven) before you rely on it.

JenerOS turns the Green into a small home server that you use from a browser. It has a store with apps such as notes, photos and music, which run on your own Green. No app has been tried on a real Green yet.

JenerOS runs from a microSD card. The system already on your Green stays on its internal storage, and this guide does not change it. **While JenerOS runs, Home Assistant is off.** Your automations stop until you go back.

There is no ready-made download yet. For now you have to [build the image](HA-GREEN.md) yourself, which needs a Linux computer and some experience.

You need:

- the JenerOS image, a file whose name ends in `.raw` or `.img`
- a microSD card of 16 GB or more, with nothing on it you want to keep
- a card reader and a Windows, Mac or Linux computer
- a network cable from the Green to your router

You do not need a screen or keyboard on the Green. You do everything in the browser on your own computer, on the same home network.

## 1. Write the card

**This erases the whole card.** Unplug other USB drives first, so you can't pick the wrong one.

1. Download, install and open [balenaEtcher](https://etcher.balena.io) or [Raspberry Pi Imager](https://www.raspberrypi.com/software/).
2. Choose the JenerOS image file. In Raspberry Pi Imager it is under "Use custom". Say no if it offers to change settings.
3. Choose your card. The size shown is a little less than the size printed on the card.
4. Start writing. Wait until the program has also checked the card.

**If Windows asks to format a drive, press Cancel.** It can ask more than once, also in the next step. That is normal. After writing, never format, clean or initialize the card, and don't change it in Disk Management. That can stop it from starting.

## 2. Choose a setup code

The code proves that the person setting up the Green is the one who had the card.

1. Take the card out of the computer and put it back in. Open the drive called **JENEROS**. On Windows it is in File Explorer under "This PC". If it doesn't appear, unplug the card reader and plug it in again.
2. Open `JENEROS-SETUP.txt` with a plain text editor, such as Notepad. Do not use Word.
3. The last line says `code=`. Type six numbers of your own right after it, with no spaces.
4. Save the file and close it. Eject the drive before you take the card out. On Windows, right-click **JENEROS** and choose **Eject**.

If the code is missing or not six numbers, the Green makes up its own code and writes it into the same file. Then you have to turn the Green off and read the file on your computer.

## 3. First start

1. Shut down your old system. In Home Assistant, open **Settings**, then **System**, use the power button at the top right and choose **Shut down system** under the advanced options. Wait until it has stopped, then unplug the power.
2. Put in the card, connect the network cable, then plug in the power.
3. Wait five to ten minutes. The first start is the slowest.
4. On your computer, type `https://jeneros.local` into the address bar of your browser. If that doesn't work, look up the Green's address in your router and open `https://` followed by that address.
5. Your browser shows a security warning, because the Green made its own certificate. That is expected. Continue only if you are on your home network. The button to continue is often behind "Advanced".
6. Type your six numbers **on that page**. Then choose a username, a password of at least six characters and a name for the box. Write them down. The name becomes the new address: a box called `green` is at `https://green.local`.
7. When setup is done, sign in with that username and password. The Green removes the code from the card.

After ten wrong codes your code stops working until the Green starts again. This page has no shutdown button, so unplug the power, wait ten seconds and plug it back in.

## 4. Restart and shut down

Open **Settings**, then **Power**, and choose **Restart** or **Shut down**. After a shutdown, wait 30 seconds before you unplug the power. To start again, plug the power back in.

Don't unplug the Green or take out the card while it is running, unless this guide tells you to. That can damage what is on the card.

## Go back to your old system

1. In JenerOS, open **Settings**, then **Power**, and choose **Shut down**.
2. Wait 30 seconds and unplug the power.
3. Take out the card and plug the power back in.

Your old system should then start from the internal storage. Your JenerOS files and apps stay on the card. To return to JenerOS, shut down your old system, unplug the power, put the card in and plug the power back in.

**Leave the Green's internal drive alone in JenerOS.** Your old system is on it. JenerOS refuses to erase a drive that has data on it, but that has not been tried on a real Green.

## If something goes wrong

**JenerOS doesn't start.** Wait ten minutes. Check the small lights where the network cable goes into the Green and the router. If they are off, push the cable in firmly or try another one.

**It still doesn't start.** Unplug the power, take out the card and plug the power back in. Your old system should start.

**After a power cut,** plug the power back in and wait ten minutes.

**The card is worn out or damaged.** Write it again, or use another card, then repeat step 2. **Writing it again erases your JenerOS files and apps.**

**You forgot your password.** There is no reset yet. You have to write the card again and repeat step 2. **That erases your JenerOS files and apps.**

**The page doesn't come back after a restart.** Wait ten minutes. Then unplug the power, wait ten seconds and plug it back in.

**You want a newer JenerOS.** Updates are off, so you have to write the card again, **which erases everything on it**. First download your files from each app in the browser. Windows cannot open the part of the card that holds them.

## What is proven

The right column was tried on a computer that imitates a Green (an emulator). It says nothing about the real card reader, network port or power.

| | One real Green | Imitated Green |
| --- | --- | --- |
| Start from the card, network, setup, sign-in | Yes | Yes |
| Restart | Yes, by typing a command | Yes |
| Restart and Shut down buttons | Not tried | Yes |
| Install and open an app | Not tried | Yes, Notes only |
| Start again after a power cut, with an app | Not tried | Yes |
| Repair a damaged card at startup | Not tried | Yes, from image 0.4.8-green5 on |
| Going back by taking out the card | Not confirmed | Not possible |
| Updates that undo themselves when they fail | Not tried | Yes, but not in normal images |
| Running for days, or many apps in 4 GB of memory | Not tried | Not tried |

## Sources and licences

JenerOS is open source under the [GPL-3.0](../LICENSE). It is built on Debian and Incus. The files that start the Green come from Nabu Casa, Home Assistant OS and Rockchip. There is no public download yet, because the licences of the board file and of Rockchip's files still have to be checked. The [build guide](HA-GREEN.md#reuse-and-licensing) has the full list.

This project is not made or supported by Nabu Casa or Home Assistant.
