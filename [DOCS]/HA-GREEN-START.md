# Try JenerOS on the Home Assistant Green

**This is an experiment.** See [what is proven](#what-is-proven) before you rely on it.

JenerOS turns the Green into a small home server that you use from a browser. You can install apps from its store, such as notes, photos and music. They run on your own box.

JenerOS runs from a microSD card. The system already on your Green stays on its internal storage, and this guide does not change it. There is no ready-made download yet. You need an image file from someone you trust, or you can [build one](HA-GREEN.md).

You need:

- a microSD card of 16 GB or more, with nothing on it you want to keep
- a card reader and a Windows, Mac or Linux computer
- a network cable from the Green to your router

You do not need a screen or keyboard on the Green. You do everything in the browser on your own computer.

## 1. Write the card

**This erases the whole card.** Unplug other USB drives first, so you can't pick the wrong one.

1. Open [balenaEtcher](https://etcher.balena.io) or [Raspberry Pi Imager](https://www.raspberrypi.com/software/).
2. Choose the JenerOS image. In Raspberry Pi Imager it is under "Use custom". Say no if it offers to change settings.
3. Choose your card. Check that the size is right.
4. Write it and let the program check it.
5. If Windows offers to format a drive, press **Cancel**.

## 2. Choose a setup code

The code proves that the person setting up the Green is the one who had the card.

1. Take the card out of the computer and put it back in. Open the drive called **JENEROS**. If it doesn't appear, unplug the card reader and plug it in again.
2. Open `JENEROS-SETUP.txt`.
3. Type six digits of your own right after `code=`, with no spaces. It should look like `code=` followed by your six digits.
4. Save the file. Eject the card before you take it out.

## 3. First start

1. Shut down the Green, then unplug its power.
2. Put in the card, connect the network cable, then plug in the power.
3. Wait about five minutes. The first start is the slowest.
4. On your computer, open **https://jeneros.local**. If that doesn't work, look up the Green's address in your router and open `https://` followed by that address.
5. Your browser warns you that it doesn't know the certificate. That is expected, because the Green made its own. Continue only if you are on your home network and this is your Green.
6. Type your six digits **on that page**, then choose a name and password. The Green removes the code from the card afterward.

After ten wrong tries the code stops working. Unplug the power, plug it back in and try again.

## 4. Restart and shut down

Open **Settings**, then **Power**. After a shutdown, wait 30 seconds before you unplug the power. To start again, plug the power back in.

Don't unplug the Green or take out the card while it is running. That can damage what is on the card.

## Go back to your old system

1. In JenerOS, open **Settings**, then **Power**, and choose **Shut down**.
2. Wait 30 seconds and unplug the power.
3. Take out the card and plug the power back in.

Your old system starts from the internal storage. Put the card back the same way to return to JenerOS. Your JenerOS files and apps stay on the card.

**Do not format or use the Green's internal drive in JenerOS.** Your old system is on it. JenerOS refuses to erase a drive that has data on it, but that has not been tried on a real Green.

## If it doesn't start

- Wait ten minutes, then check that the network cable's lights are on.
- Go back to your old system with the steps above. If nothing answers, you have to unplug the power without shutting down first.
- Write the card again, or try another card. Cards wear out. **Writing it again erases your JenerOS files and apps.**

**Forgot your password?** There is no reset yet. You have to write the card again.

**After a power cut,** plug the power back in and wait ten minutes.

## What is proven

| | One real Green | Emulator |
| --- | --- | --- |
| Start from the card, network, setup, sign-in | Yes | Yes |
| Restart | Yes, by command | Yes |
| Restart and Shut down buttons | Not tried | Yes |
| Install and open an app | Not tried | Yes, Notes only |
| Start again after a power cut, with an app | Not tried | Yes |
| Repair a damaged card at startup | Not tried | Yes, but not in a finished image yet |
| Going back by taking out the card | Not confirmed | Not possible |
| Running for days, or many apps in 4 GB of memory | Not tried | Not tried |

**Updates are off.** A newer JenerOS means writing the card again, **which erases everything on it**. Copy your files off the card first. Safe updates that go back by themselves are being tested in the emulator.

## Sources and licences

JenerOS is free software under the [GPL-3.0](../LICENSE). It is built on Debian, Incus, and start-up files from Nabu Casa and Rockchip. The full list is in the [build guide](HA-GREEN.md#reuse-and-licensing). There is no public download yet because the licences of two of those files still have to be checked.

This project is not made or supported by Nabu Casa or Home Assistant.
