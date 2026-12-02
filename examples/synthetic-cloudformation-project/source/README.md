# Hanabi shop

The infrastructure of a made-up shop, written as CloudFormation templates.

- `stacks/root.yaml` makes one stack an environment out of `network.yaml`, `data.yaml` and
  `app.json`. `params/` holds what each environment gives it.
- `functions/` is deployed on its own with the serverless command line and reads what the
  other stacks export.
