# AWS ECS module (single-region reference)

This module provisions a single-region deployment of the FDI IIoT cloud
control plane on AWS using **EKS** + **MSK (Kafka)** + **RDS** + **EMQX
Operator**. It is the reference deployment we use for our primary region
(`ap-southeast-1`, Singapore).

For VN-resident deployments, the equivalent module lives under
`modules/vng-cloud/` (VNG Cloud Kubernetes Engine + managed Postgres).

## Inputs

| Name              | Type    | Description                              |
|-------------------|---------|------------------------------------------|
| `region`          | string  | AWS region                               |
| `vpc_cidr`        | string  | VPC CIDR (eg. `10.40.0.0/16`)            |
| `eks_version`     | string  | EKS Kubernetes version                   |
| `node_instance`   | string  | Node group instance type                 |
| `node_count`      | number  | Desired node count                       |
| `tags`            | map     | Resource tags                            |

## Outputs

- `cluster_name`
- `cluster_endpoint`
- `cluster_oidc_provider`
- `mqtt_lb_dns`

## Usage

```hcl
module "fdi_iiot" {
  source = "../../modules/aws-ecs"

  region        = "ap-southeast-1"
  vpc_cidr      = "10.40.0.0/16"
  eks_version   = "1.29"
  node_instance = "m6i.large"
  node_count    = 4
  tags = {
    project = "fdi-iiot-gateway"
    env     = "production"
  }
}
```

> Implementation files in this scaffold are stubs — fill in `main.tf`,
> `variables.tf`, `outputs.tf` with the resource definitions for your AWS
> account. The Helm release is applied separately via Flux/Argo CD against
> the cluster output here.
