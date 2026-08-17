# Bug Reproduction

## 包的性质

当前 test_model_fix 保存的是被测模型修复后的结果源码，不是初始含 Bug 源码。要复现原始缺陷，必须检出下面固定的 parent SHA；不要在当前修复结果源码上期待重新出现修复前失败。生成系统使用的可信验证补丁和完整验证日志仅在本地留存，不提交到结果分支。

## 问题现象

备件明明没出库，工单却一路走到并网恢复了，先不要修改代码，帮我查清楚原因。

线上实测（HTTP）：

  - 仓库里 CELL-9 只有 1 件，检修工单授权、双人进舱后申领 5 件，工单正确进入 parts_suspended（触发紧急采购）。
  - 这时仓管直接调 POST /api/workorders/{id}/confirm-parts 签字，接口返回 200，工单状态变成 parts_confirmed。
  - 可是 GET /api/parts 显示 CELL-9 的 stock 还是 1、reserved 还是 0，出库单也没有仓管签字，等于备件从来没出过库。
  - 接着 complete、request-restoration、approve-restoration 全部 200，工单最终 restoration_approved —— 在备件没到、双签没完成的情况下就把机舱恢复并网了。
  - 对照：先做紧急采购补货再签字，流程和账目都是对的。

请说明是哪个 Go 文件、哪个符号的什么行为导致仓管签字在仓库无法供货时仍然“成功”，以及它如何一路造成上面账实不符和越过双签的结果。请给出实际证据。这一轮只要诊断结论，请先不要修改仓库里的代码。

## 含 Bug 版本

- 仓库：11DingKing/go-eb409f-t020-05
- 仓库地址：https://github.com/11DingKing/go-eb409f-t020-05.git
- parent SHA：d89a15d7d90264006eb220985ab9046359c1fd78

## 复现步骤

```bash
git clone -- https://github.com/11DingKing/go-eb409f-t020-05.git bug-repro
cd bug-repro
git checkout --detach d89a15d7d90264006eb220985ab9046359c1fd78
go test ./internal/dispatch -run "^TestConfirmPartsOnUnavailableRequisition$" -count=1 -v
```

## 双架构完整错误信息

### linux/amd64

- 容器内复现预期退出码：1
- 容器内复现实际退出码：1

stdout：

```text
$ go test ./internal/dispatch -run "^TestConfirmPartsOnUnavailableRequisition$" -count=1 -v
=== RUN   TestConfirmPartsOnUnavailableRequisition
    confirm_parts_test.go:41: manager signature accepted for a requisition the warehouse cannot serve: order &{ID:WO-1 CabinID:C-50 Type:maintenance Priority:normal State:parts_confirmed InspectorID: EngineerIDs:[eng-1 eng-2] ChiefID: AuthorizedChiefID:chief-1 Anomaly:<nil> PartsRequisitionID:REQ-1 TimeoutAt:2026-08-17 07:37:06.618088793 +0000 UTC m=+300.017385863 CreatedAt:2026-08-17 07:32:06.617752256 +0000 UTC m=+0.017049325 UpdatedAt:2026-08-17 07:32:06.618815326 +0000 UTC m=+0.018112395 ClosedAt:0001-01-01 00:00:00 +0000 UTC}
--- FAIL: TestConfirmPartsOnUnavailableRequisition (0.01s)
FAIL
FAIL	microgrid-ops/internal/dispatch	0.152s
FAIL

```

stderr：

```text
(empty)
```

### linux/arm64

- 容器内复现预期退出码：1
- 容器内复现实际退出码：1

stdout：

```text
$ go test ./internal/dispatch -run "^TestConfirmPartsOnUnavailableRequisition$" -count=1 -v
=== RUN   TestConfirmPartsOnUnavailableRequisition
    confirm_parts_test.go:41: manager signature accepted for a requisition the warehouse cannot serve: order &{ID:WO-1 CabinID:C-50 Type:maintenance Priority:normal State:parts_confirmed InspectorID: EngineerIDs:[eng-1 eng-2] ChiefID: AuthorizedChiefID:chief-1 Anomaly:<nil> PartsRequisitionID:REQ-1 TimeoutAt:2026-08-17 07:37:37.879353539 +0000 UTC m=+300.000699575 CreatedAt:2026-08-17 07:32:37.879350747 +0000 UTC m=+0.000696742 UpdatedAt:2026-08-17 07:32:37.879358789 +0000 UTC m=+0.000704784 ClosedAt:0001-01-01 00:00:00 +0000 UTC}
--- FAIL: TestConfirmPartsOnUnavailableRequisition (0.00s)
FAIL
FAIL	microgrid-ops/internal/dispatch	0.007s
FAIL

```

stderr：

```text
(empty)
```

## 通过条件

准确定位 internal/dispatch/dispatch.go 的 (*Orchestrator).ConfirmParts：丢弃了 parts.(*Inventory).ConfirmRequisition 返回的 error
解释 ConfirmRequisition 对 out_of_stock 出库单返回 “cannot confirm out-of-stock requisition ...; emergency procurement required” 且不写 ManagerID/ManagerSigned、不扣减 Stock/Reserved、状态保持 out_of_stock；ConfirmParts 把该 error 丢掉后仍执行 orders.Transition(orderID, StatePartsConfirmed)（parts_suspended → parts_confirmed 是 allowedTransitions 的合法边），HTTP 层因此返回 200；此后 CompleteRepair / RequestRestoration / ApproveRestoration 的前置校验只看工单状态，于是在备件从未出库、双签从未完成的情况下走通 repair_completed → pending_restoration → restoration_approved 并 Thaw 机舱，形成账实不符
结论有代码阅读或定向复现证据（如 go test ./internal/dispatch -run '^TestConfirmPartsOnUnavailableRequisition$' -count=1 -v，或按题面用 HTTP 复现库存未扣减而工单一路推进）；目标仓库保持零改动
