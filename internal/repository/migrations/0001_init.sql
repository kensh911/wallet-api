CREATE TABLE wallets (
    id         UUID        PRIMARY KEY,
    owner      TEXT        NOT NULL,
    balance    BIGINT      NOT NULL DEFAULT 0 CONSTRAINT wallets_balance_non_negative CHECK (balance >= 0),
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE operations (
    seq            BIGINT      GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    id             UUID        NOT NULL UNIQUE,
    wallet_id      UUID        NOT NULL REFERENCES wallets (id),
    type           TEXT        NOT NULL CHECK (type IN ('DEPOSIT', 'WITHDRAW', 'TRANSFER_OUT', 'TRANSFER_IN')),
    amount         BIGINT      NOT NULL,
    balance_after  BIGINT      NOT NULL,
    related_wallet UUID        REFERENCES wallets (id),
    created_at     TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX operations_wallet_seq_idx ON operations (wallet_id, seq);
