terraform {
  required_version = ">= 1.5"
}

provider "aws" {
  region = "us-east-1"
}

variable "name" {
  type    = string
  default = "demo ${var.x} }"
}

# The bucket.
resource "aws_s3_bucket" "logs" {
  bucket = var.name
  tags = {
    Env = "dev"
  }
}

data "aws_caller_identity" "me" {}

locals {
  prefix = "x"
}

output "arn" {
  value = aws_s3_bucket.logs.arn
}
