---
title: Take payments with Stripe
description: Connect your Stripe account so people can pay for plans by card.
---

People pay on Stripe's own page and the money goes to your Stripe account. MUM never sees a card. It only asks Stripe who has paid.

## Connect it

1. In your Stripe dashboard, create a **restricted key**. Such a key can do only what you allow.
2. Set **Checkout Sessions**, **Subscriptions** and **Customer portal** to **Write**. Leave the rest on **None**.
3. In MUM, open **Settings → Subscriptions** and paste the key.

MUM checks the key with Stripe before saving it and never shows it again. There is nothing to open in your router: MUM asks Stripe, Stripe doesn't call MUM.

If people join with an invite, also turn on [signing in with a media server login](../open-to-others/#how-people-sign-in). They need it to open MUM and pay.

## Try it without real money

1. Use a key from Stripe's test mode.
2. Turn on **Allow test payments** in MUM.
3. Join a plan with one of Stripe's test cards, such as `4242 4242 4242 4242` with any future date.
4. Check that the access arrived, then end the plan.

:::caution
Turn **Allow test payments** off again afterwards. Test cards are public, so anyone who knows one could get the plan for free.
:::

When everything works, replace the key with one from live mode.

## What members can do

Under **Subscription** in their account, **Manage payment** opens Stripe's page, where members can change their card or cancel. If they cancel, they keep the plan until the time they paid for is over.

## Refunds

Give refunds in your Stripe dashboard. Ending someone's plan in MUM stops future payments but doesn't return money they already paid.
