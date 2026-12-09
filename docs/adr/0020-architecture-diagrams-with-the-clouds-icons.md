---
id: adr-0020
date: 2026-11-27
---

# ADR 0020: Architecture diagrams with the clouds' own icons

- Status: accepted
- Date: 2026-11-27
- Builds on: ADR 0006 (domains), ADR 0009 (the explorer and its content security policy), ADR 0015
  and ADR 0017 (Terraform and CloudFormation)

## Context

The owner asked for architecture diagrams that show each cloud resource with its official icon
(AWS, Azure, Google Cloud), "draw.io based or any other way". The explorer draws a structure
diagram of boxes and lines in its own markup, with no picture (docs/design.md). Three questions
follow: how to hand a diagram to a tool that has the icons, whether the icons may be put into
this repository or into the files atlas writes, and which other formats were worth it.

## Decision 1: a draw.io file, with icons named from draw.io's libraries

`atlas export --format drawio --out <file>` writes an uncompressed draw.io file (`mxfile`, one
page, `mxGraphModel`). draw.io ships shape libraries for the three clouds, and a cell names a
shape by its style (`shape=mxgraph.aws4.rds_instance`, `image=img/lib/azure2/security/Key_Vaults.svg`,
`shape=mxgraph.gcp2.compute_engine_2`). The file holds those names and no picture: draw.io draws
them from what it ships. Nothing of an icon set is copied into this repository or into the file.

What is drawn (`internal/drawio`, a pure package):

1. **Vertices.** Every entity whose core type is `resource` or `component`: resources, data
   sources, module calls, templates, packages. Configuration, documents and claims are not drawn.
   A label is the entity's name; a status other than confirmed is written under it. Each cell
   carries the entity's ID, type, status and resource type as attributes (draw.io's "Edit Data").
2. **Edges.** Every relationship between two vertices, labelled with its type, in the colour and
   the line of its status as docs/design.md gives them: solid for confirmed, dashed for an
   inference or a conflict, dotted for a proposal or an unknown.
3. **Boxes.** A vertex is placed, in this order, inside a network boundary, inside what it is
   `part_of` (a template), or inside the directory its first piece of evidence is in (an
   environment or a module). A resource goes into a boundary only when a **confirmed**
   relationship ties it to the boundary, the boundary is in the same box, and it is the only
   boundary of the tightest rank it is tied to (subnet over network over resource group). Two of
   the same rank leave it where it was. The boundaries are `aws_vpc`, `aws_subnet`,
   `AWS::EC2::VPC`, `AWS::EC2::Subnet`, `azurerm_resource_group`, `azurerm_virtual_network`,
   `azurerm_subnet`, `google_compute_network` and `google_compute_subnetwork`. The relationship
   that put a vertex in a box is not drawn again as a line; the report counts it as drawn by
   containment, and the integration test holds that every relationship is drawn one way or the
   other.
4. **Bundles.** When one vertex has relationships of one type and status to every vertex inside
   a box it is not in, and at least three of them, they are one thicker edge to the box,
   labelled `depends_on ×N`, carrying every relationship ID. A Terraform module call depends on
   every resource of its module; without this the call is a fan of a dozen lines.
5. **Layout.** In each box, its children are put in columns by the longest path along the edges
   between them (lifted to the children), with edges that close a cycle left out, and ordered in
   a column by where what leads to them stands. A column holds at most eight cells. A key of the
   five lines, and what a limit cut, are written under the drawing.
6. **Bounds.** As a context: `--seed <id>` (repeatable; a resource or a component), `--depth`
   and `--max-entities`, validated by `core.RetrievalLimitsSchema` (depth 0 to 8, default 2;
   entities 1 to 500, default 50). Without a seed, the diagram is every resource and component in
   ID order up to the limit. What a limit cut is in the output and under the drawing.
7. **What the file holds.** Names, types and statuses: short pieces of sources. The index is
   scanned for secrets before the file is written, as for the explorer, and the text output asks
   to look at the file before sharing it. Labels are plain text (`html=0`): draw.io does not read
   a name as markup.

The resource type comes from the reading that wrote the entity: the address of a Terraform
resource (`terraform.ResourceTypeOf`) and the start of the description a template's resource
always has (`cloudformation.ResourceTypeOf`). An entity of a vocabulary type that neither wrote
(the synthetic AWS project) is drawn as the first Terraform type of its vocabulary type.

The table from resource types to shapes is in `internal/drawio/shapes.go`: 73 Terraform types (64, and 9 settings of a bucket)
and 61 CloudFormation types of AWS, 52 types of Azure, 40 of Google Cloud. A type of a provider
not in the table is drawn with the provider's general icon (`mxgraph.aws4.general`,
`azure2/general/All_Resources.svg`, `mxgraph.gcp2.cloud`) and listed in the output as unmapped;
anything else is a plain box. Every name in the table was read from draw.io's sidebar
definitions at jgraph/drawio commit `44dc33fb` (`Sidebar-AWS4.js`, `Sidebar-Azure2.js`,
`Sidebar-GCP2.js`), with the colour of the AWS category the library gives it. draw.io's GCP
library holds the product icons as inline pictures in its sidebar, not as named shapes, so the
GCP column names its general glyphs (a compute engine, a network, a key); these are not Google's
product icons.

Measured on the fixtures (docs/measurements/drawio.md): every vertex in the tables is drawn and
every relationship between two of them is drawn; the AWS types of both fixtures have an icon of
their own (40 of 40, 27 of 27), Azure 22 of 23 (`azurerm_client_config`, a data source that is no
resource, has the general icon).

## Decision 2: no icon is bundled; a pack of the user's own goes into the local page only

What the three publishers say (read 2026-11-27):

- **AWS Architecture Icons**, https://aws.amazon.com/architecture/icons/: "We allow customers and
  partners to use these toolkits and assets to create architecture diagrams." and "You can also
  put icons in materials like whitepapers, presentations, data sheets, and posters." Nothing
  about redistributing the files. The trademark guidelines,
  https://aws.amazon.com/trademark-guidelines/ (section 15), say "In most cases, AWS does not
  provide licenses or other authorization for use of AWS content in third party publications,
  including screenshots, diagrams, code, documentation".
- **Azure architecture icons**, https://learn.microsoft.com/en-us/azure/architecture/icons/
  ("Icon terms"): "Microsoft permits the use of these icons in architectural diagrams, training
  materials, or documentation. You can copy, distribute, and display the icons only for the
  permitted use unless granted explicit permission by Microsoft. Microsoft reserves all other
  rights." The download asks to agree to these terms; the guidelines forbid cropping, flipping,
  rotating or distorting an icon.
- **Google Cloud icons**, https://cloud.google.com/icons: the terms could not be read from the
  page itself (it is drawn by script). Older decks of the icons on Google Docs, as a web search
  quoted them (not read in full, and not the current terms), say the logos "may be used to
  accurately reference Google's technology and tools, for instance in architecture diagrams".
  Nothing found allows redistribution as part of software. Unverified: the current terms of the
  download.
- **draw.io's libraries**, https://github.com/jgraph/drawio (README and `src/main/webapp/stencils/LICENSE`):
  the code is Apache 2.0; the icon sets may not be used in Atlassian products, a restriction that
  "does not apply to end-user diagram output", and "some icons are originally defined by
  third-party copyright holders; we have verified that all original licenses permit use in this
  project". That is draw.io's statement about draw.io, not a licence for another project.

None of the three clearly allows committing the icons to an MIT repository or writing them into a
file atlas produces for anyone to pass on. So no icon is in this repository and none is in a file
atlas writes on its own. The draw.io file names shapes and leaves the drawing to draw.io, the
tool each publisher's terms are written for.

For the explorer, a person may use icons they downloaded themselves, under the terms they agreed
to: `atlas explore --icons <dir>`. The directory holds the SVG files and `icons.json`, an object
from a type (a resource type such as `aws_db_instance` or `AWS::RDS::DBInstance`, or an entity
type such as `aws:db_instance`) to the name of a file beside it. The icons go into
`.atlas/explorer.html` on that machine only; `atlas export` has no such option, because a file to
share is where redistribution begins.

An SVG file is untrusted input. `internal/svgicon` (pure) keeps only elements that draw shapes or
gradients and attributes that draw, with values that cannot name anything outside the icon; a
style attribute is read for its drawing declarations; every ID is prefixed so that two icons do
not share a gradient. What is kept is data in the data document, which the page turns back into
elements with `createElementNS`, through the same allow-list again (`views/diagram.ts`) and the
lists of `vnode.ts`, which gained the shapes and gradients and their attributes. No markup of a
file is parsed in the page, and the content security policy of ADR 0009 is unchanged:
`img-src` is still absent. A manifest that names a path, a file that is not a regular file of the
pack or larger than 256 KiB, or an icon that keeps nothing stops the run with `invalid_icons`;
errors name file names, never where the pack is.

## Decision 3: other formats, compared and not built

| Format                      | Icons                                                                                                          | Offline                                       | Verdict                                                                      |
| --------------------------- | -------------------------------------------------------------------------------------------------------------- | --------------------------------------------- | ---------------------------------------------------------------------------- |
| draw.io (built)             | AWS4, Azure2 and GCP2 libraries ship with draw.io; the file names them                                         | yes, in draw.io desktop                       | editable, the format architects already use                                  |
| Mermaid `architecture-beta` | registered icon packs (Iconify JSON, e.g. `logos`) that the renderer must be given, usually fetched from a CDN | only if the pack is bundled with the renderer | the pack would have to be redistributed, which is the problem of decision 2  |
| D2                          | an icon is a URL (`icon: https://icons.terrastruct.com/...`), fetched when rendered                            | no, unless the user hosts the icons           | a network call at render time; layout engines differ between local and cloud |
| PlantUML C4 / AWS-PlantUML  | `!include` of icon libraries (aws-icons-for-plantuml), usually by URL; local copies are the icons again        | with local copies of the libraries            | the same redistribution question, and a Java renderer                        |

A Mermaid or D2 writer is a few hundred lines on top of `internal/drawio`'s model, but none of
them draws an icon without fetching it or shipping it, so none adds what was asked for. They can
be added later as text formats without icons if someone needs one.

## How it was verified, and what was not

- The file is read back as XML by the unit tests (`internal/drawio`), the command line's tests
  and `internal/integration/drawio_fixture_test.go`: every parent, source and target is a cell,
  every cell fits in its box, names are text in attributes.
- The files of the three fixtures were drawn by mxGraph 4.2.2 (draw.io's drawing library, from
  npm, in a scratch directory, not in this repository) in a headless Chromium that could reach no
  network: no error, and the boxes, nesting and lines are as described. mxGraph alone has none of
  draw.io's libraries, so the icons drew as plain shapes there.
- draw.io (desktop or CLI) is not installed on the machine this was built on and was not
  installed for it, and draw.io's embed needs the network. **The icons themselves are not
  verified visually**; the names are verified against draw.io's sidebar definitions.
- The icon pack is held by a browser test (`tests/e2e/icons.e2e.ts`): an icon with a gradient is
  drawn in its box under the page's policy, with no console error and no request.

## Consequences

- `atlas export` has `--format html|drawio`, `--seed`, `--depth` and `--max-entities`; `atlas
explore` has `--icons`. The help text changed in those two lines, and the recorded output of
  `--help` was written again (`testdata/parity/cli/errors.json`, 4 invocations). The explorer page
  changed, so its recorded size and hash were written again.
- `internal/drawio` and `internal/svgicon` are pure; `internal/archtest` holds both.
- No principle of docs/architecture.md changes. Nesting a resource in a boundary is a way of
  drawing a confirmed relationship, never a new statement; an inference stays a dashed line.
- Not drawn: regions. The index holds a region only as a configuration value, which a diagram
  does not resolve. Security groups are drawn as resources with lines, not as the boxes AWS
  diagrams sometimes use, since membership in one is not containment.
