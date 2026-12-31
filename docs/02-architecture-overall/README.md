# 02 Architecture Overall

Parent index: [Podzone Documentation Index](../README.md).

## C1: System context

```mermaid
flowchart LR
    Team["Store owner and team"] --> P["Podzone"]
    Guest["Visitor who tries the editor"] --> P
    P --> Mail["Mail server"]
    P -.->|"later"| Partner["Print and shipping partners, marketplaces"]
```

## C2: Containers

```mermaid
flowchart LR
    B["Browser"] --> E["edge: Caddy with the pages of web/ and editor/"]
    E -->|"sign-in, at the base address"| A["accounts"]
    A -->|"makes and lists workspaces"| T["tenant-manager"]
    A --> ADB[("accounts")]
    P -->|"who signed in"| A
    E -->|"addresses of workspaces"| T
    E -->|"shops and their photos"| SF["storefront"]
    E -->|"blank products"| CA["catalog"]
    E -->|"platform.…"| CP["catalog manage"]
    CP --> CDB[("catalog")]
    CP --> S3
    SF --> V[("Valkey")]
    SF --> P["podzone: requests"]
    E -->|"orders of buyers"| C["checkout"]
    C -->|"gRPC"| P
    P -->|"changes of shops"| K[("Kafka")]
    K --> SF
    SF -->|"views"| K
    K --> W
    E -->|"everything else"| P
    B -->|"signed links to files"| S3["S3 storage"]
    P --> S3
    W["podzone: jobs"] --> S3
    T --> TDB[("tenant_manager")]
    P --> PDB[("podzone")]
    W --> PDB
    T --> WDB[("tenant_…, one for each workspace")]
    P --> WDB
    W --> WDB
```

| Program | Work |
|---|---|
| `edge` | Pages and routing by path. In development, Vite serves the pages and Caddy only routes |
| `accounts` | Where people sign up and sign in, with a password or Google, and choose a workspace. A workspace asks it who somebody is, see [PZEP-0087](../09-pzep/PZEP-0087-sign-in-before-choosing-a-workspace.md). A program of `tenant-manager` |
| `tenant-manager` | The list of workspaces, their addresses and who is in which. It makes the database of a workspace |
| `catalog` | The blank products that designs are printed on, for everybody. Files in the storage, see [PZEP-0064](../09-pzep/PZEP-0064-catalog.md) |
| `catalog manage` | The page at `platform.<base domain>` where people of the platform add blank products. It has its own accounts and database, and everything else works without it, see [PZEP-0071](../09-pzep/PZEP-0071-page-for-blank-products.md) |
| `storefront` | The public pages of shops, which it asks from podzone and keeps, see [PZEP-0049](../09-pzep/PZEP-0049-storefront.md) |
| `checkout` | Takes orders of buyers and their payments, and gives them to podzone, see [PZEP-0053](../09-pzep/PZEP-0053-checkout.md). The payments are a mock, so only development and staging have it |
| `podzone` | Everything else, see its [design](../03-architecture-detail-design/services/podzone/README.md). It runs twice from one image: for requests, and for jobs such as rendering |

All data is in PostgreSQL, and files are in S3-compatible storage. Valkey only has copies
of public pages. The databases of workspaces can be on several servers, see [PZEP-0051](../09-pzep/PZEP-0051-cells.md).
A cell can also have its own programs and queue. `switchyard` then stands behind the edge and sends each request to the cell
of its workspace, see [PZEP-0063](../09-pzep/PZEP-0063-pods-of-a-cell.md).
Kafka has events with ids and times for a week, see [PZEP-0050](../09-pzep/PZEP-0050-events-through-kafka.md).
Everything besides views works without it.

## Who owns which data

| Where | Data |
|---|---|
| `accounts` | The account of each person: password, connection to Google, passkeys, second factor |
| `tenant_<id>` | One workspace: members, sessions, roles, all records of its stores, history. Nothing of another workspace |
| `podzone` | What is the same for everybody: blank products. And the queue of jobs, with the workspace on each |
| `tenant_manager` | Workspaces, their state and address, and which email is a member of which. That list only shows the way: a workspace asks its own members |
| S3 | Pictures, mockups and print files, under the id of the workspace |

## Boundaries

- A workspace is separated by its database. A store is separated by the scope of a role and by checks on each record.
- Every request is authorized in `podzone`. The browser only hides what would be refused.
- Orders and designs change through actions only, one transaction each.
- Drawing a design happens in the browser. The server checks the drawn file and makes mockups and print files from it.
- metap has what is general, such as sign-in, records, permissions and jobs. This repository has only what is about
  print-on-demand.

How it came to this: [PZEP-0030](../09-pzep/PZEP-0030-move-to-metap.md) and
[PZEP-0031](../09-pzep/PZEP-0031-full-move-to-metap-and-stores.md).
