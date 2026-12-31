---
title: Use an authenticator app
description: Ask for a code from your phone when you sign in, so a stolen password isn't enough.
---

With an authenticator app, signing in takes two things: your password or media server login, and a 6-digit code from your phone. Everyone can turn it on for their own account, and whoever runs MUM can [require it](#choose-who-has-to-use-one).

Any authenticator app works, such as Google Authenticator, Microsoft Authenticator, 1Password or Aegis. Most password managers can do it too.

## Set it up

1. Open **Account Settings → Credentials**.
2. Next to **Authenticator app**, choose **Set up**.
3. Enter your MUM password. If you don't have one, sign in to one of your linked media servers instead.
4. Scan the QR code with your app. On a phone, choose **Open my authenticator app** or type the key.
5. Enter the code the app shows. MUM turns it on and signs out your other devices.
6. Save the 10 recovery codes somewhere other than your phone, then choose **Done**.

**You should see** a green **On** next to **Authenticator app**, and how many recovery codes are left.

:::caution[Save your recovery codes]
They are the way in when you lose your phone, and MUM shows them only once.
:::

## Sign in with it

Sign in as you always do: with your password, Plex, Discord or another media server login. MUM then asks for the code. It comes after every kind of sign-in.

On a phone you enter the code. On a computer you can also [approve with your phone](#approve-with-your-phone).

Devices that are signed in aren't asked again until they have to sign in.

**The code doesn't work?** Codes change every 30 seconds and each works once, so try the newest one. If it keeps happening, set your phone's time to automatic. The computer MUM runs on needs the right time too.

After 5 wrong codes in a row, your account waits 15 minutes before it takes another one. Each further 5 double the wait, up to a day. You get a notification about it, because whoever entered them already got past your password.

## Approve with your phone

When you sign in on a computer, MUM shows a QR code next to the 6-digit code.

1. Scan it with your phone's camera. MUM opens and shows who is signing in, from which browser and address.
2. The computer now shows a number. Pick the same one on your phone.
3. The computer signs in by itself.

If MUM is already open on your phone, it asks there by itself and you don't have to scan anything.

**Your phone has to be signed in to the same account.** The first time, sign in on it and enter the code from your authenticator app. After that it can approve. A device that was approved by your phone can't approve others until it has signed in with a code itself.

**It isn't you?** Choose **Not me**. The sign-in stops, and you can change your password and sign out your other devices from there. Someone knows your password or media server login, so do it right away.

Things to know:

- You have 2 minutes. After that, choose **Show a new QR code** on the computer.
- A wrong number stops the sign-in. Start again on the computer.
- After **Not me**, or 3 wrong numbers in a row, approving is off for 15 minutes. The 6-digit code keeps working.

**No QR code, or your phone can't open it?** Your phone has to reach MUM at the address in the QR code. A home network address only works while the phone is on the same network. MUM shows no QR code when only that computer can open it, such as at `localhost`. Enter the 6-digit code instead, or see [Test it with your phone](../open-to-others/#test-it-with-your-phone).

## Set it up while signing in

If the person who runs MUM requires an authenticator app and you have none, MUM asks you to set it up right after your password or media server login:

1. If you signed in another way but have a MUM password, enter that password first.
2. Scan the QR code with your app. On a phone, choose **Open my authenticator app** or type the key.
3. Enter the code the app shows.
4. Save the recovery codes, tick **I saved these somewhere safe** and choose **Done**.

You're then signed in. Your other devices are signed out.

## If you lose your phone

1. Sign in and choose **Use a recovery code**.
2. Enter one of the codes you saved. Each works once.
3. Open **Account Settings → Credentials** and choose **Turn off**, using another recovery code.
4. Set it up again on your new phone.

Running low? Choose **New recovery codes**. The earlier ones stop working.

**No recovery codes left?** The owner can turn it off for you: on your page under **Settings → Users & Access → People**, in the **Security** tab, with **Turn off** next to **Authenticator app**. You're signed out everywhere and can set it up again. Administrators can't do this for each other.

If you're the owner, follow [Locked out](../locked-out/).

**Moving to a new phone?** While you still have the old one, choose **Turn off** and set it up again on the new one. If your account has to use one, turning it off signs you out, and you set it up when you sign in again.

## Choose who has to use one

Only the owner can change this.

1. Set up your own authenticator app first. You can't require one without it.
2. Open **Settings → Users & Access → General**.
3. Under **Authenticator app**, choose who has to use one, then save:

| Choice | Who that is |
| --- | --- |
| **Nobody** | Everyone decides for themselves. This is how MUM starts. |
| **Administrators** | The owner and everyone with the Administrator permission. |
| **Anyone with an admin role** | Also people whose [role](../roles/) lets them manage a part of MUM, such as requests or users. |
| **Everyone** | Every account, including people who only use a media server login. |

**You should see** how many people haven't set one up yet. They're asked to at their next sign-in, before they can use MUM.

People who are signed in stay signed in, but they can't manage anything until they have set one up. MUM shows them how at the top of the page. The rest, such as requesting movies, keeps working.

:::tip[Tell people first]
Until someone has set theirs up, whoever knows their password can do it in their place. Ask them to sign out and in again soon. If it does happen, the owner can turn it off on their page.
:::

## If you run MUM

- Nobody can see someone else's codes or recovery codes, not even the owner.
- `authenticator.key` in the data folder protects them. It's in every [backup](../backup-and-update/). Without it, people who use an authenticator app can't sign in.
