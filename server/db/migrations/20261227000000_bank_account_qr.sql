-- +goose Up
-- The bank's own QR picture, uploaded by the member; '' when there is none.
ALTER TABLE member_bank_accounts ADD COLUMN qr_url text DEFAULT '' NOT NULL;

-- +goose Down
ALTER TABLE member_bank_accounts DROP COLUMN qr_url;
