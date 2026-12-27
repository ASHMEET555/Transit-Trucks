"""Retire leftover Playwright fixtures in the local demo database."""

import os
import sys

import psycopg2

DSN = os.environ.get("E2E_DATABASE_URL") or os.environ.get(
    "DATABASE_URL",
    "postgres://transitops:transitops@127.0.0.1:55432/transitops",
)


def main() -> int:
    conn = psycopg2.connect(DSN)
    conn.autocommit = True
    cur = conn.cursor()
    cur.execute(
        """
        UPDATE trips
           SET status = 'Cancelled', updated_at = now()
         WHERE (vehicle_reg LIKE 'ZZ-E2E-%'
             OR vehicle_reg LIKE 'AA-E2E-%'
             OR vehicle_reg LIKE 'VH-LC-%')
           AND status IN ('Draft', 'Dispatched')
        """
    )
    cur.execute(
        """
        UPDATE vehicles
           SET status = 'Retired', updated_at = now()
         WHERE registration_number LIKE 'ZZ-E2E-%'
            OR registration_number LIKE 'AA-E2E-%'
            OR registration_number LIKE 'VH-LC-%'
        """
    )
    cur.execute(
        """
        UPDATE drivers
           SET status = 'Off Duty', updated_at = now()
         WHERE license_number LIKE 'DL-ZZ-%'
            OR license_number LIKE 'DL-AA-%'
            OR license_number LIKE 'DL-LC-%'
        """
    )
    conn.close()
    return 0


if __name__ == "__main__":
    sys.exit(main())
