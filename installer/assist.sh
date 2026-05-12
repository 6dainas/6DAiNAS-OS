#!/bin/bash
###
 # @Description: 6DAiNAS-OS assist script
 # @Website: https://6dainas.cloud
 # Based on CasaOS by IceWhale. Modified for 6DAiNAS-OS. 
### 

version_0_2_11() {
  sysctl -w net.core.rmem_max=2500000
}

version_0_2_11