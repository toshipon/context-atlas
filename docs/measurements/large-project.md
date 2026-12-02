# The large synthetic project

`internal/largeproject` writes Terraform for Azure in four environments (dev, stg, prod, dr) and
for AWS in three (dev, stg, prod), the modules they call, variable files with values per
environment, comments that hold reasons, six decision records and requirements. Every name and
value is invented. It stands in for a real project the repository may not hold.

| Scale | Files | Managed resources | Entities | Relationships | Claims | Explorer file |
| ----- | ----- | ----------------- | -------- | ------------- | ------ | ------------- |
| 1     | 89    | 509               | 2,847    | 4,307         | 2,313  | 5.8 MB        |
| 12    | 89    | 5,129             | 21,195   | 31,367        | 16,526 | 39.8 MB       |

Scale 12 makes an explorer file as large as that of the real project (39 MB). The real project
has about 540 resources with more settings each; the synthetic one reaches the same size with
more resources of fewer settings. A resource is counted when it is managed (`resource:`, not a
data source).

## The explorer in a browser

`pnpm e2e tests/e2e/large.e2e.ts`, at scale 12, on the owner's machine (Apple silicon, 10 cores)
while other work ran (load average about 20). Each page was opened from disk in a fresh tab of
Chromium; "shown" is from asking for the page to its heading on the screen, which includes
reading and parsing the document (39.7 MB when these runs were made). One run each; the times moved by about 100 ms between
runs, as the machine was busy.

Before (the Overview of ADR 0009):

| Page                       | Shown  | Heap  | Elements | Characters |
| -------------------------- | ------ | ----- | -------- | ---------- |
| Overview                   | 588 ms | 66 MB | 25,508   | 151,498    |
| a directory with every env | 296 ms | 58 MB | 2,009    | 12,669     |
| a shared module            | 232 ms | 57 MB | 1,047    | 6,235      |
| a variable                 | 278 ms | 57 MB | 620      | 3,652      |
| a type of 10,000 entities  | 275 ms | 59 MB | 3,931    | 25,149     |
| a search                   | 557 ms | 96 MB | 1,489    | 10,439     |
| Learning                   | 301 ms | 56 MB | 484      | 2,168      |

After (ADR 0022 and 0023, and the project section of ADR 0021 from main), with the budget each
page is held to. The file was 39.8 MB.

| Page                       | Shown  | Heap   | Elements | Characters |
| -------------------------- | ------ | ------ | -------- | ---------- |
| Overview                   | 255 ms | 69 MB  | 2,350    | 13,119     |
| a directory with every env | 242 ms | 57 MB  | 2,074    | 12,960     |
| a shared module            | 240 ms | 58 MB  | 1,108    | 6,561      |
| a variable                 | 287 ms | 57 MB  | 727      | 4,182      |
| a type of 10,000 entities  | 261 ms | 57 MB  | 460      | 815        |
| a search                   | 463 ms | 95 MB  | 1,922    | 15,110     |
| Learning                   | 211 ms | 57 MB  | 492      | 2,168      |
| the structure              | 238 ms | 65 MB  | 472      | 941        |
| the decision log           | 238 ms | 57 MB  | 605      | 3,696      |
| the gaps of one kind       | 233 ms | 57 MB  | 1,043    | 7,973      |
| a comparison               | 245 ms | 57 MB  | 1,285    | 7,938      |
| the settings of a family   | 308 ms | 57 MB  | 2,221    | 15,954     |
| **Budget**                 | 1.5 s  | 160 MB | 5,000    | 20,000     |

Opening the largest place of the structure (`azure/env/prod`, 100 roots drawn) took 129 ms; the
budget is 500 ms.

What limits "shown": the document is read with `JSON.parse` and arranged once
(`createLookup`, 144 ms at scale 12 in Node; places 49 ms), and the page is then drawn. The
Overview was slow because it drew 25,508 elements; it now draws 2,008, and its time is close to
that of the other pages, which is the cost of reading the document. A file several times larger
would need the document read in parts, which the single file of ADR 0009 does not allow.

## After ADR 0027

The Overview gained the generated summary (here: the note that there is none, and the command),
the diagram of components of the largest environment (13 boxes), the reasons and the settings
that differ with no reason recorded. One run of `pnpm e2e`, scale 12:

| Page     | Shown  | Heap  | Elements | Characters |
| -------- | ------ | ----- | -------- | ---------- |
| Overview | 281 ms | 70 MB | 3,096    | 19,786     |

The characters are what limits this page now, 214 under the budget of 20,000. Of the text, by
section, as the page builds it (`textOf`, which also counts the titles of the drawing): the
project section of ADR 0026 9,131, the reasons 1,827, the components 1,818. A first version
that also listed every flow of the environment and ten reasons and twelve settings came to
22,855; the flows are on the page of the environment now, and five reasons and six settings
are listed, each list with its count and a way to the rest. The time did not move beyond the
noise of one run (269 and 281 ms).

## The index and `atlas summarize` of a project as large as a real one (ADR 0028)

`go run ./internal/tools/largeproject -out <dir> -scale 12 -sections 9000` adds 450
specifications in Japanese of 20 headings each, read as sections and open to a model. The index
then holds 30,699 entities, 40,411 relationships, 16,976 claims and 31,226 pieces of evidence,
more of every kind than the owner's (about 24,000, 33,000 and 27,000, with 8,800 sections).

| What                                                | Before ADR 0028                 | After         |
| --------------------------------------------------- | ------------------------------- | ------------- |
| The index, scale 12                                 | 53,473,242 B                    | 41,516,795 B  |
| The index, scale 12 and 9,000 sections              | 68,605,698 B, refused           | 53,004,270 B  |
| `atlas search`, scale 12 and 9,000 sections: memory | (refused)                       | 426 to 453 MB |
| `atlas summarize --dry-run`: estimated tokens       | 57,219                          | 51,745        |
| Excerpts shown in full in two component prompts     | 4                               | 0             |
| With `--max-tokens 30000`: left out                 | 11, the environments among them | none          |

Before is the build of `main` at 3c934bc for the size (it refuses to read the index with the
sections, so its plan was read with the first commit of ADR 0028, which only changes how the
index is written); after is the last commit of the ADR. Memory is the maximum resident set
size of three runs of one search (`/usr/bin/time -l`). With 30,000 tokens, before, the 21
components were planned after the architecture and took the budget, so 9 components, the
environments and the pointers were left out; after, the four explanations of the whole come
first and every component's prompt is held to its share (about 1,000 tokens each here).

## After ADR 0037

The large project asks for no sections, so it has no flows and no terms; why gives each of up to
six decisions its reason on a line of its own. One run of `pnpm e2e`, scale 12:

| Page     | Shown  | Heap  | Elements | Characters |
| -------- | ------ | ----- | -------- | ---------- |
| Overview | 302 ms | 71 MB | 3,141    | 20,228     |

The Overview of `main` (6e9d504) is 19,802 characters on the same project, measured with
`pnpm overview:check`: the reasons of five decisions and a sixth decision with its reason add 426. The budget of characters is 21,000 now; the time, the heap and the elements did not move
beyond the noise of one run.
