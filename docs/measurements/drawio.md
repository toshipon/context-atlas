# draw.io files of the fixtures

`atlas export --format drawio` (ADR 0020) on the three fixtures of infrastructure, measured by
`internal/integration/drawio_fixture_test.go` against the tables written by hand in each
fixture's `ground-truth/`. The test fails when a number moves.

```sh
go test ./internal/integration -run TestDrawioFilesOfTheFixtures -v
```

A vertex is expected for every entity of the tables that is not configuration: resources, data
sources, module calls, templates. A relationship is expected for every edge of the tables (with
those only true through a module call, or worked out across templates) whose two ends are
expected vertices. It is drawn as a line when an edge of the file carries its ID, and by
containment when its first end is drawn inside its second.

| Measure                                                  | AWS Terraform | Azure Terraform | CloudFormation |
| -------------------------------------------------------- | ------------- | --------------- | -------------- |
| Vertices: in the tables / in the file / both             | 43 / 43 / 43  | 29 / 29 / 29    | 32 / 32 / 32   |
| Relationships between two vertices, in the tables        | 112           | 74              | 90             |
| drawn as a line                                          | 105           | 67              | 58             |
| drawn by containment (part of, or inside a boundary)     | 7             | 7               | 32             |
| not drawn                                                | 0             | 0               | 0              |
| Edges in the file                                        | 71            | 43              | 44             |
| of them, one edge for several relationships (ADR 0125)   | 3             | 6               | 3              |
| Resources of a provider / with an icon of their own type | 40 / 40 (AWS) | 23 / 22 (Azure) | 27 / 27 (AWS)  |

The one Azure resource with the general icon is `data.azurerm_client_config.current`: a data
source that reads who is signed in, not a resource with an icon.

No fixture is of Google Cloud. A made-up network in the tests of the command line
(`TestAtlasExportDrawsGoogleCloudResources`) has six resources, five of them with a glyph of
their own (`google_dataflow_job` has the general one), and the instance drawn inside its
subnetwork inside its network.

The relationships of one type and status between two vertices, either way, are one edge, the way
their records go, and several of one type from one vertex to every vertex of a box one edge to the
box (ADR 0125): 3, 6 and 3 edges stand for several. ADR 0091 had made one edge of every
relationship of one status between two vertices, with the words of each (52, 38 and 32 edges, 22,
11 and 15 of them for several); readers took `依存 / 割り当て` for one relationship.

Without `--max-entities 500` the default of 50 draws each fixture whole: 43, 29 and 32 vertices.
