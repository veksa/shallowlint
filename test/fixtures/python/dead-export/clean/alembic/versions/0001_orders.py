"""The orders table."""

import sqlalchemy as sa
from alembic import op

import demo.naming
from demo.columns import Money, currency

revision = "0001"


def upgrade():
    op.create_table("orders", sa.Column("total", Money(currency())), schema=demo.naming.schema())
