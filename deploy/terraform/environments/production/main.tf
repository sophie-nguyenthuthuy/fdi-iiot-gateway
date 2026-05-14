terraform {
  required_version = ">= 1.7"
  required_providers {
    aws       = { source = "hashicorp/aws",       version = "~> 5.40" }
    kubernetes = { source = "hashicorp/kubernetes", version = "~> 2.27" }
    helm      = { source = "hashicorp/helm",      version = "~> 2.13" }
  }
  backend "s3" {
    bucket         = "fdi-iiot-tfstate"
    key            = "production/aws-ap-southeast-1.tfstate"
    region         = "ap-southeast-1"
    dynamodb_table = "fdi-iiot-tfstate-lock"
    encrypt        = true
  }
}

provider "aws" {
  region = var.region
}

module "platform" {
  source        = "../../modules/aws-ecs"
  region        = var.region
  vpc_cidr      = "10.40.0.0/16"
  eks_version   = "1.29"
  node_instance = "m6i.large"
  node_count    = 5
  tags = {
    project = "fdi-iiot-gateway"
    env     = "production"
    owner   = "platform-eng"
  }
}

output "cluster_endpoint" { value = module.platform.cluster_endpoint }
output "mqtt_lb_dns"      { value = module.platform.mqtt_lb_dns }
