BEGIN TRANSACTION;

INSERT INTO regions VALUES
  (1, '华东'),
  (2, '华北'),
  (3, '华南');

INSERT INTO departments VALUES
  (1, '总部'),
  (2, '研发中心'),
  (3, '项目管理部'),
  (4, '采购部');

INSERT INTO employees VALUES
  (1, '张总', 1, NULL);

INSERT INTO employees VALUES
  (2, '李研发', 2, 1);

INSERT INTO employees VALUES
  (3, '王项目', 3, 1),
  (4, '赵采购', 4, 1),
  (5, '陈工程师', 2, 2);

INSERT INTO customers VALUES
  (101, '华东示例客户', 1, 3),
  (102, '华北示例客户', 2, 3),
  (103, '华南示例客户', 3, NULL);

INSERT INTO products VALUES
  (201, 'SKU-PLATFORM', '平台许可', 120000.00),
  (202, 'SKU-IMPL', '实施服务', 80000.00),
  (203, 'SKU-SUPPORT', '年度运维', 30000.00),
  (204, 'SKU-HARDWARE', '配套硬件', 15000.00);

INSERT INTO projects VALUES
  (301, '华东数字化一期', 101, 3, 2, '执行中'),
  (302, '华北平台升级', 102, 3, 1, '执行中'),
  (303, '华南实施项目', 103, 3, NULL, '规划中'),
  (304, '华东运维续约', 101, 3, 2, '已完成');

INSERT INTO project_assignments VALUES
  (301, 2, '技术负责人'),
  (301, 3, '项目经理'),
  (301, 5, '开发工程师'),
  (302, 2, '技术负责人'),
  (302, 3, '项目经理'),
  (303, 3, '项目经理'),
  (304, 3, '项目经理'),
  (304, 5, '支持工程师');

INSERT INTO work_logs VALUES
  (401, 301, 2, DATE '2026-11-02', 6.00),
  (402, 301, 3, DATE '2026-11-02', 4.00),
  (403, 301, 5, DATE '2026-11-03', 8.00),
  (404, 302, 2, DATE '2026-11-04', 5.50),
  (405, 302, 3, DATE '2026-11-04', 3.50),
  (406, 304, 5, DATE '2026-11-05', 7.00);

INSERT INTO purchase_orders VALUES
  (501, 301, DATE '2026-11-05'),
  (502, 302, DATE '2026-11-06'),
  (503, 303, DATE '2026-11-07');

INSERT INTO purchase_order_lines VALUES
  (501, 1, 201, 1, 110000.00),
  (501, 2, 204, 2, 14000.00),
  (502, 1, 202, 1, 76000.00),
  (503, 1, 203, 1, 28000.00);

INSERT INTO invoices VALUES
  (601, 301, DATE '2026-11-10'),
  (602, 301, DATE '2026-11-20'),
  (603, 302, DATE '2026-11-12'),
  (604, 304, DATE '2026-11-15');

INSERT INTO invoice_lines VALUES
  (601, 1, 201, 120000.00),
  (602, 1, 202, 80000.00),
  (603, 1, 203, 30000.00),
  (604, 1, 203, 30000.00);

COMMIT;
