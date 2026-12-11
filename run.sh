#!/bin/bash
set -euo pipefail

# 定义部署位置；配置文件和日志均以服务目录为基准。
project_name="go-layout"
base_path="/opt/app/firefly/microservice"
node_path="${base_path}/${project_name}/main"
log_file="./nohup.log"
# 为 Sidecar 摘流、请求收尾和日志刷新留出时间，可按部署环境调整。
stop_timeout_seconds="${STOP_TIMEOUT_SECONDS:-60}"

log() {
  echo "$(date '+%Y-%m-%d %H:%M:%S') - $1"
}

# 按命令起始的完整可执行路径匹配，避免误匹配路径前缀或其他进程的参数。
find_pids() {
  local processes pid command
  processes=$(ps -eo pid=,args=) || return 1
  while read -r pid command; do
    if [[ "$command" == "$node_path" || "$command" == "$node_path "* ]]; then
      printf '%s\n' "$pid"
    fi
  done <<< "$processes"
}

# 等待时重新核对 PID 归属；僵尸进程已完成退出，不再占用服务资源。
is_running() {
  local pid=$1 state command
  if ! read -r state command < <(ps -p "$pid" -o stat= -o args=); then
    return 1
  fi
  [[ "$state" != Z* && ( "$command" == "$node_path" || "$command" == "$node_path "* ) ]]
}

stop_process() {
  local pid=$1 deadline
  if ! is_running "$pid"; then
    return 0
  fi
  log "尝试优雅停止进程: $pid"
  if ! kill -TERM "$pid"; then
    if is_running "$pid"; then
      log "发送退出信号失败，取消重启: $pid"
      return 1
    fi
    return 0
  fi
  deadline=$((SECONDS + stop_timeout_seconds))
  while is_running "$pid"; do
    if (( SECONDS >= deadline )); then
      # 超时交由运维检查，不强杀尚在收尾的进程，也不启动重叠实例。
      log "等待进程退出超过 ${stop_timeout_seconds}s，取消重启: $pid"
      return 1
    fi
    sleep 1
  done
  log "进程已退出: $pid"
}

# 先校验配置及新二进制，避免停止旧服务后才发现无法启动。
if [[ ! "$stop_timeout_seconds" =~ ^[1-9][0-9]{0,4}$ ]]; then
  log "STOP_TIMEOUT_SECONDS 必须为 1 到 99999 的整数秒数"
  exit 1
fi
if [[ ! -x "$node_path" ]]; then
  log "服务二进制不存在或不可执行: $node_path"
  exit 1
fi
cd "${base_path}/${project_name}"

log "停止旧节点..."
if ! node_pids=$(find_pids); then
  log "读取进程列表失败，取消重启"
  exit 1
fi
while IFS= read -r pid; do
  if [[ -n "$pid" ]]; then
    stop_process "$pid" || exit 1
  fi
done <<< "$node_pids"

log "启动新节点..."
nohup "$node_path" > "$log_file" 2>&1 &
node_pid=$!

# 这里只检查启动存活；业务就绪仍由管理端口和服务注册链路判断。
sleep 5
if is_running "$node_pid"; then
  log "新节点启动成功，PID: $node_pid"
else
  log "新节点启动失败，请检查日志: $log_file"
  exit 1
fi
log "服务更新完成"
