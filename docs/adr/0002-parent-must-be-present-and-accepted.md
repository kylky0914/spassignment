# A parent must be present *and accepted*, not merely present

§4.1 says a parent "must already exist in PostgreSQL or be present somewhere in the uploaded file."
Read literally, "present" includes rows that were themselves Rejected — which would insert children
of assets that are never persisted, and the foreign key would stop us. We therefore read it as
**present in the file and itself accepted**, and record that as an assumption under §11.

Validation runs as a **fixpoint over the Accepted Set**: reject, re-check the survivors, repeat until
stable. Cascade then falls out of the parent-exists rule rather than being a separate feature, and
the same pass satisfies §4.1's root-resolution bullet.

## Consequences

A Rejected row can reject its descendants. Those are counted as **Cascade Rejections** and reported
separately from **Direct Rejections**, because a cascade clears on its own once its ancestor is
fixed — the user needs to know how many problems they actually have to solve.

The supplied fixture cannot distinguish this rule from plain root resolution: `PNL-CY-D` is the only
row in the file whose validity depends on it, and it fails both ways. A discriminating test — a valid
panel beneath a switchboard rejected for a non-structural reason, such as a negative `rating_kva` —
must be written by hand, because passing on `grid_assets.csv` proves nothing here.
