terraform {
  required_version = ">= 1.0"
  required_providers {
    aws = {
      source  = "hashicorp/aws"
      version = ">= 5.0"
    }
  }
}

resource "aws_db_subnet_group" "workergraph" {
  name       = "${var.name}-db-subnet"
  subnet_ids = var.subnet_ids

  tags = merge(var.tags, {
    Name = "${var.name}-db-subnet"
  })
}

resource "aws_security_group" "db" {
  name_prefix = "${var.name}-db-"
  vpc_id      = var.vpc_id

  ingress {
    from_port   = 5432
    to_port     = 5432
    protocol    = "tcp"
    cidr_blocks = ["10.0.0.0/8"]
    description = "PostgreSQL access from VPC"
  }

  egress {
    from_port   = 0
    to_port     = 0
    protocol    = "-1"
    cidr_blocks = ["0.0.0.0/0"]
  }

  tags = merge(var.tags, {
    Name = "${var.name}-db-sg"
  })
}

resource "aws_db_instance" "workergraph" {
  identifier     = "${var.name}-postgres"
  engine         = "postgres"
  engine_version = "16"
  instance_class = var.db_instance_class

  allocated_storage     = var.db_allocated_storage
  max_allocated_storage = var.db_allocated_storage * 2

  db_name  = "workergraph"
  username = "workergraph"
  password = var.db_password

  db_subnet_group_name   = aws_db_subnet_group.workergraph.name
  vpc_security_group_ids = [aws_security_group.db.id]

  backup_retention_period = 7
  skip_final_snapshot     = false
  final_snapshot_identifier = "${var.name}-final-snapshot"

  storage_encrypted = true
  multi_az          = false

  tags = merge(var.tags, {
    Name = "${var.name}-postgres"
  })
}

output "db_endpoint" {
  description = "RDS instance endpoint"
  value       = aws_db_instance.workergraph.endpoint
}

output "db_connection_string" {
  description = "PostgreSQL connection string for WorkerGraph config"
  value       = "postgres://workergraph:${var.db_password}@${aws_db_instance.workergraph.endpoint}/workergraph?sslmode=require"
  sensitive   = true
}
