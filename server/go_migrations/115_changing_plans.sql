-- A plan paid every month can also be paid every year. The amount is in the
-- same currency as the price.
ALTER TABLE plans ADD COLUMN year_amount INTEGER CHECK(year_amount IS NULL OR year_amount BETWEEN 1 AND 99999999 AND price_every IS NOT NULL AND price_every='month');

-- What a member pays, which stays the same when the plan's price changes. Null
-- while they don't pay: on a free plan, for life, or during a free trial.
ALTER TABLE plan_members ADD COLUMN price_amount INTEGER;
ALTER TABLE plan_members ADD COLUMN price_currency TEXT;
ALTER TABLE plan_members ADD COLUMN price_every TEXT CHECK(price_every IS NULL OR price_every IN ('month','year'));
UPDATE plan_members SET (price_amount,price_currency,price_every)=(SELECT c.price_amount,c.price_currency,c.price_every FROM stripe_subscriptions s JOIN stripe_checkouts c ON c.id=s.checkout_id WHERE s.member_id=plan_members.id ORDER BY s.created_at DESC LIMIT 1);
UPDATE plan_members SET (price_amount,price_currency,price_every)=(SELECT p.price_amount,p.price_currency,p.price_every FROM plans p WHERE p.id=plan_members.plan_id)
 WHERE price_amount IS NULL AND trial=0 AND ends_at IS NOT NULL;

-- The free plan someone moves to when this one ends. moves_at_end is set when
-- they asked for it themselves, so there is no grace period first.
ALTER TABLE plan_members ADD COLUMN next_plan_id INTEGER REFERENCES plans(id);
ALTER TABLE plan_members ADD COLUMN moves_at_end INTEGER NOT NULL DEFAULT 0 CHECK(moves_at_end IN (0,1));
-- Set after changing plans, until what only the plan before gave was taken.
ALTER TABLE plan_members ADD COLUMN changed INTEGER NOT NULL DEFAULT 0 CHECK(changed IN (0,1));

-- Someone who changes plans pays as the same customer. replaces is the
-- subscription that is cancelled once the new one is paid, and credit is set
-- when Stripe then credits its unused time.
ALTER TABLE stripe_checkouts ADD COLUMN customer TEXT;
ALTER TABLE stripe_checkouts ADD COLUMN replaces TEXT;
ALTER TABLE stripe_subscriptions ADD COLUMN credit INTEGER NOT NULL DEFAULT 0 CHECK(credit IN (0,1));
