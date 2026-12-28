-- Someone who has to use an authenticator app and has none sets it up while
-- signing in. The held sign-in keeps the new app's secret, encrypted like
-- those in account_authenticators, until the first code comes back.
ALTER TABLE sign_in_code_checks ADD COLUMN set_up_secret BLOB;
