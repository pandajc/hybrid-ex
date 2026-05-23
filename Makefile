# Makefile for hybrid-ex
# 使用方法:
#   make              - 构建所有服务
#   make <service>    - 构建单个服务 (如: make match-svr)
#   make run svc=<service>- 运行已编译的服务 (不重新编译)

BINARY_DIR = bin
SERVICE_DIR = service
# 自动发现 service/ 目录下的所有服务
SERVICES := $(shell ls -d $(SERVICE_DIR)/*/ 2>/dev/null | xargs -n1 basename)
GOFLAGS = -v
LDFLAGS = -s -w

# 颜色输出
BLUE := \033[0;34m
GREEN := \033[0;32m
YELLOW := \033[0;33m
RED := \033[0;31m
NC := \033[0m

.PHONY: all clean run help $(SERVICES) $(addprefix run-,$(SERVICES))

# 默认目标
all: banner $(SERVICES)

banner:
	@echo "$(BLUE)========================================$(NC)"
	@echo "$(BLUE)Building hybrid-ex services$(NC)"
	@echo "$(BLUE)========================================$(NC)"

# 构建单个服务
$(SERVICES):
	@echo "$(BLUE)Building $@...$(NC)"
	@mkdir -p $(BINARY_DIR)
	@cd $(SERVICE_DIR)/$@ && go build $(GOFLAGS) -ldflags "$(LDFLAGS)" -o ../../$(BINARY_DIR)/$@
	@echo "$(GREEN)✓ $@ built successfully$(NC)"

# 运行服务（编译后运行）
# 用法: make run <service>
run:
	$(eval SVC := $(word 2,$(MAKECMDGOALS)))
	@if [ -z "$(SVC)" ] && [ -z "$(svc)" ]; then \
		echo "$(RED)Error: 请指定服务名$(NC)"; \
		echo "$(YELLOW)用法: make run <service>$(NC)"; \
		echo "$(YELLOW)可用服务: $(SERVICES)$(NC)"; \
		exit 1; \
	fi
	$(eval SVC := $(if $(svc),$(svc),$(SVC)))
	@echo "$(BLUE)Building and running $(SVC)...$(NC)"
	@mkdir -p $(BINARY_DIR)
	@cd $(SERVICE_DIR)/$(SVC) && go build $(GOFLAGS) -ldflags "$(LDFLAGS)" -o ../../$(BINARY_DIR)/$(SVC)
	@echo "$(GREEN)✓ $(SVC) built successfully$(NC)"
	@cd $(SERVICE_DIR)/$(SVC) && ../../$(BINARY_DIR)/$(SVC)

# 清理构建产物
clean:
	@echo "$(YELLOW)Cleaning build artifacts...$(NC)"
	@rm -rf $(BINARY_DIR)
	@find . -type f -name "*-svr" -executable -delete 2>/dev/null || true
	@echo "$(GREEN)✓ Cleaned$(NC)"

# 帮助信息
help:
	@echo "$(BLUE)hybrid-ex Makefile$(NC)"
	@echo ""
	@echo "$(GREEN)可用命令:$(NC)"
	@echo "  make                  - 构建所有服务"
	@echo "  make <service>        - 构建单个服务"
	@echo "  make run <name>       - 编译并运行服务"
	@echo "  make clean            - 清理构建产物"
	@echo "  make help             - 显示此帮助信息"
	@echo ""
	@echo "$(GREEN)可用服务:$(NC) $(SERVICES)"
	@echo ""
	@echo "$(GREEN)示例:$(NC)"
	@echo "  make                  # 构建所有"
	@echo "  make match-svr        # 只构建 match-svr"
	@echo "  make run match-svr    # 编译并运行 match-svr"
	@echo "  make clean            # 清理"
