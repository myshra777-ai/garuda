-- Bind new approvals to the declarative policy set evaluated at approval time.
ALTER TABLE synthesized_rulebooks ADD COLUMN IF NOT EXISTS policy_set_fingerprint TEXT;
