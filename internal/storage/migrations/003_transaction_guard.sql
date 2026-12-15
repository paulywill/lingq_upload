-- Do not silently discard a conflicting amount during reconciliation.
CREATE TRIGGER check_point_transaction BEFORE INSERT ON point_transactions
WHEN EXISTS (
    SELECT 1 FROM point_transactions
    WHERE account_id = NEW.account_id AND transaction_id = NEW.transaction_id
      AND (occurred_at != NEW.occurred_at OR kind != NEW.kind
           OR amount_hundredths != NEW.amount_hundredths)
)
BEGIN
    SELECT RAISE(ABORT, 'conflicting point transaction');
END;
