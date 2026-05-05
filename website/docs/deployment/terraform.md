---
title: Terraform (AWS)
sidebar_position: 5
---

# Terraform — AWS RDS

WorkerGraph includes a Terraform module at `deploy/terraform/aws/` that provisions an AWS RDS PostgreSQL instance for production use.

## Prerequisites

- Terraform ≥ 1.0
- AWS Provider ≥ 5.0
- An existing VPC with subnets

## Usage

```hcl
module "workergraph_db" {
  source = "./deploy/terraform/aws"

  vpc_id     = "vpc-0123456789abcdef0"
  subnet_ids = ["subnet-aaa", "subnet-bbb"]
  db_password = var.db_password

  tags = {
    Environment = "production"
    Project     = "workergraph"
  }
}

output "db_dsn" {
  value     = module.workergraph_db.db_connection_string
  sensitive = true
}
```

## Variables

| Name | Type | Default | Required | Description |
|------|------|---------|----------|-------------|
| `name` | `string` | `"workergraph"` | no | Name prefix for all resources |
| `vpc_id` | `string` | — | **yes** | VPC ID for the deployment |
| `subnet_ids` | `list(string)` | — | **yes** | Subnet IDs for the RDS instance |
| `db_instance_class` | `string` | `"db.t3.micro"` | no | RDS instance class |
| `db_allocated_storage` | `number` | `20` | no | Allocated storage in GB |
| `db_password` | `string` | — | **yes** | Database master password (sensitive) |
| `tags` | `map(string)` | `{}` | no | Tags to apply to all resources |

## Outputs

| Name | Description |
|------|-------------|
| `db_endpoint` | RDS instance endpoint (`host:port`) |
| `db_connection_string` | Full PostgreSQL connection string for WorkerGraph config (sensitive) |

## What Gets Created

- **DB Subnet Group** — associates the RDS instance with the provided subnets
- **Security Group** — allows PostgreSQL (port 5432) access from `10.0.0.0/8`
- **RDS Instance** — PostgreSQL 16, encrypted at rest, 7-day backup retention, auto-scaling storage up to 2× allocated

## Deploy

```bash
cd deploy/terraform/aws

terraform init
terraform plan \
  -var="vpc_id=vpc-xxx" \
  -var='subnet_ids=["subnet-aaa","subnet-bbb"]' \
  -var="db_password=changeme"
terraform apply
```

## Connecting WorkerGraph

Use the `db_connection_string` output in your `workergraph.yaml`:

```yaml
database:
  driver: postgres
  dsn: "postgres://workergraph:changeme@workergraph-postgres.xxx.us-east-1.rds.amazonaws.com:5432/workergraph?sslmode=require"
```

Or pass it via environment variable:

```bash
export WG_DATABASE_DRIVER=postgres
export WG_DATABASE_DSN=$(terraform output -raw db_connection_string)
```

## Further Reading

- [Kubernetes and Helm](./kubernetes.md) — deploy the WorkerGraph server on Kubernetes
- [Production Operations](./production.md) — security, monitoring, and backup best practices
