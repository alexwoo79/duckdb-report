-- 独立 ER 图测试库：不创建 ER_DIAGRAM，只使用物理主键、唯一键和外键。
BEGIN TRANSACTION;

DROP TABLE IF EXISTS invoice_lines;
DROP TABLE IF EXISTS invoices;
DROP TABLE IF EXISTS purchase_order_lines;
DROP TABLE IF EXISTS purchase_orders;
DROP TABLE IF EXISTS work_logs;
DROP TABLE IF EXISTS project_assignments;
DROP TABLE IF EXISTS projects;
DROP TABLE IF EXISTS products;
DROP TABLE IF EXISTS customers;
DROP TABLE IF EXISTS employees;
DROP TABLE IF EXISTS departments;
DROP TABLE IF EXISTS regions;

CREATE OR REPLACE TABLE regions (
  region_id INTEGER PRIMARY KEY,
  region_name VARCHAR NOT NULL
);

CREATE OR REPLACE TABLE departments (
  department_id INTEGER PRIMARY KEY,
  department_name VARCHAR NOT NULL
);

CREATE OR REPLACE TABLE employees (
  employee_id INTEGER PRIMARY KEY,
  employee_name VARCHAR NOT NULL,
  department_id INTEGER NOT NULL,
  manager_employee_id INTEGER,
  CONSTRAINT fk_employee_department
    FOREIGN KEY (department_id)
    REFERENCES departments(department_id),
  CONSTRAINT fk_employee_manager
    FOREIGN KEY (manager_employee_id)
    REFERENCES employees(employee_id)
);

CREATE OR REPLACE TABLE customers (
  customer_id INTEGER PRIMARY KEY,
  customer_name VARCHAR NOT NULL,
  region_id INTEGER NOT NULL,
  account_manager_employee_id INTEGER,
  CONSTRAINT fk_customer_region
    FOREIGN KEY (region_id)
    REFERENCES regions(region_id),
  CONSTRAINT fk_customer_account_manager
    FOREIGN KEY (account_manager_employee_id)
    REFERENCES employees(employee_id)
);

CREATE OR REPLACE TABLE products (
  product_id INTEGER PRIMARY KEY,
  sku VARCHAR UNIQUE NOT NULL,
  product_name VARCHAR NOT NULL,
  standard_price DECIMAL(12, 2) NOT NULL
);

CREATE OR REPLACE TABLE projects (
  project_id INTEGER PRIMARY KEY,
  project_name VARCHAR NOT NULL,
  customer_id INTEGER NOT NULL,
  owner_employee_id INTEGER NOT NULL,
  reviewer_employee_id INTEGER,
  status VARCHAR NOT NULL,
  CONSTRAINT fk_project_customer
    FOREIGN KEY (customer_id)
    REFERENCES customers(customer_id),
  CONSTRAINT fk_project_owner
    FOREIGN KEY (owner_employee_id)
    REFERENCES employees(employee_id),
  CONSTRAINT fk_project_reviewer
    FOREIGN KEY (reviewer_employee_id)
    REFERENCES employees(employee_id)
);

CREATE OR REPLACE TABLE project_assignments (
  project_id INTEGER NOT NULL,
  employee_id INTEGER NOT NULL,
  role_name VARCHAR NOT NULL,
  PRIMARY KEY (project_id, employee_id),
  CONSTRAINT fk_assignment_project
    FOREIGN KEY (project_id)
    REFERENCES projects(project_id),
  CONSTRAINT fk_assignment_employee
    FOREIGN KEY (employee_id)
    REFERENCES employees(employee_id)
);

CREATE OR REPLACE TABLE work_logs (
  work_log_id INTEGER PRIMARY KEY,
  project_id INTEGER NOT NULL,
  employee_id INTEGER NOT NULL,
  work_date DATE NOT NULL,
  hours DECIMAL(5, 2) NOT NULL,
  CONSTRAINT fk_work_log_assignment
    FOREIGN KEY (project_id, employee_id)
    REFERENCES project_assignments(project_id, employee_id)
);

CREATE OR REPLACE TABLE purchase_orders (
  purchase_order_id INTEGER PRIMARY KEY,
  project_id INTEGER NOT NULL,
  order_date DATE NOT NULL,
  CONSTRAINT fk_purchase_order_project
    FOREIGN KEY (project_id)
    REFERENCES projects(project_id)
);

CREATE OR REPLACE TABLE purchase_order_lines (
  purchase_order_id INTEGER NOT NULL,
  line_no INTEGER NOT NULL,
  product_id INTEGER NOT NULL,
  quantity INTEGER NOT NULL,
  unit_price DECIMAL(12, 2) NOT NULL,
  PRIMARY KEY (purchase_order_id, line_no),
  CONSTRAINT fk_purchase_order_line_order
    FOREIGN KEY (purchase_order_id)
    REFERENCES purchase_orders(purchase_order_id),
  CONSTRAINT fk_purchase_order_line_product
    FOREIGN KEY (product_id)
    REFERENCES products(product_id)
);

CREATE OR REPLACE TABLE invoices (
  invoice_id INTEGER PRIMARY KEY,
  project_id INTEGER NOT NULL,
  invoice_date DATE NOT NULL,
  CONSTRAINT fk_invoice_project
    FOREIGN KEY (project_id)
    REFERENCES projects(project_id)
);

CREATE OR REPLACE TABLE invoice_lines (
  invoice_id INTEGER NOT NULL,
  line_no INTEGER NOT NULL,
  product_id INTEGER NOT NULL,
  amount DECIMAL(12, 2) NOT NULL,
  PRIMARY KEY (invoice_id, line_no),
  CONSTRAINT fk_invoice_line_invoice
    FOREIGN KEY (invoice_id)
    REFERENCES invoices(invoice_id),
  CONSTRAINT fk_invoice_line_product
    FOREIGN KEY (product_id)
    REFERENCES products(product_id)
);

COMMIT;
