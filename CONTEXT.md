# Smart Grid Asset Management

Ingests master asset data extracted as CSV from upstream source systems, validates it, and lets
users explore and search the resulting substation hierarchy.

## Language

### The hierarchy

**Asset**:
A single piece of grid equipment or the substation containing it. Identified by its `asset_id`.
_Avoid_: Record, item, node, equipment

**Asset Type**:
Which of the five kinds an Asset is: `SUBSTATION`, `TRANSFORMER`, `LV_BOARD`, `SWITCHBOARD`,
`SWITCHBOARD_PANEL`. Determines what may parent it.
_Avoid_: Category, class, kind

**Substation**:
The root of an Asset tree. The only Asset Type with no parent.
_Avoid_: Site, station, root node

**Permitted Parent**:
The single Asset Type allowed to parent a given Asset Type. Substations have none; transformers,
LV boards and switchboards take a substation; panels take a switchboard.
_Avoid_: Valid parent, allowed hierarchy

**Root Resolution**:
Walking an Asset's parent chain through the Accepted Set to confirm it terminates at a Substation.
Distinct from the Permitted Parent check — an Asset can satisfy every per-row rule and still fail
Root Resolution.
_Avoid_: Ancestry check, tree validation

**Operational Status**:
The service state of an Asset: `IN_SERVICE`, `MAINTENANCE`, `OUT_OF_SERVICE`.
_Avoid_: State, condition, status

### Importing

**Import**:
One uploaded CSV, validated and applied as a single transaction.
_Avoid_: Upload, batch, ingestion, job

**Refused Import**:
An upload declined whole, before validation runs, so it never becomes an Import. It produces no row
outcomes at all — a Refused Import is therefore not a file of Rejected rows, and the
`total = imported + rejected` invariant is never evaluated for it.
_Avoid_: Rejected import, failed upload, aborted import

**Accepted Set**:
The rows of an Import that have passed validation. A parent reference resolves against the Accepted
Set plus what is already stored — never against the raw file, since a Rejected row is never
persisted. Rejecting a row therefore removes it from the Accepted Set and can reject its
descendants in turn.
_Avoid_: Valid rows, candidate set, staging set

**Structural Field**:
A field an Import may never change on an existing Asset: `asset_id`, `asset_type`,
`parent_asset_id`. A row attempting to change one is Rejected.
_Avoid_: Immutable field, key field

**Attribute Field**:
A field an Import may overwrite on an existing Asset: `asset_name`, `operational_status`,
`voltage_kv`, `rating_kva`, `manufacturer`, `model`, `serial_number`, `commissioned_date`.
_Avoid_: Mutable field, data field

### Import outcomes

Every row of an Import ends in exactly one of these four. `total = imported + rejected`, where
`imported = inserted + updated + unchanged`.

**Inserted**:
The Asset did not exist and was created.
_Avoid_: Created, new, added

**Updated**:
The Asset existed, its Structural Fields matched, and at least one Attribute Field differed.
_Avoid_: Modified, changed, upserted

**Unchanged**:
The Asset existed and every field was identical. Accepted, but nothing was written.
_Avoid_: Skipped, duplicate, no-op

**Rejected**:
The row failed a validation rule, or attempted to change a Structural Field. Reported with its
original CSV row number, the raw row as submitted, its `asset_id` where available, and a validation
message.
_Avoid_: Failed, invalid, error, dropped

**Direct Rejection**:
A Rejected row that broke a rule on its own terms — a bad value, a missing field, an illegal parent
type. The user must change this row to fix it.
_Avoid_: Primary rejection, real error

**Cascade Rejection**:
A Rejected row that is only invalid because an ancestor was Rejected, leaving it outside the
Accepted Set. It clears on its own once the ancestor is fixed, so it is counted separately from
Direct Rejections.
_Avoid_: Secondary rejection, knock-on, orphan

**Imported**:
Accepted rather than Rejected — the sum of Inserted, Updated and Unchanged. Note that an Imported
row has not necessarily changed anything.
_Avoid_: Successful, accepted, processed
