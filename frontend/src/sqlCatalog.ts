// Static DuckDB vocabulary used by the SQL editor: keywords, types, and the
// commonly used built-in functions with signatures and short descriptions.

export type SQLFunctionKind =
  | "aggregate"
  | "window"
  | "numeric"
  | "string"
  | "datetime"
  | "list"
  | "struct"
  | "json"
  | "conditional"
  | "table"
  | "system";

export interface SQLFunctionInfo {
  name: string;
  signature: string;
  description: string;
  kind: SQLFunctionKind;
}

export const FUNCTION_KIND_LABEL: Record<SQLFunctionKind, string> = {
  aggregate: "聚合",
  window: "窗口",
  numeric: "数值",
  string: "字符串",
  datetime: "日期时间",
  list: "列表",
  struct: "结构/映射",
  json: "JSON",
  conditional: "条件",
  table: "表函数",
  system: "系统",
};

const words = (value: string) => value.split(/\s+/).filter(Boolean);

export const DUCKDB_KEYWORDS: string[] = words(`
  abort absolute access action add admin after aggregate all alter always analyse analyze and
  anti any array as asc asof assertion assignment asymmetric at attach attribute authorization
  backward before begin between bigint binary bit boolean both by cache call called cascade
  cascaded case cast catalog centuries century chain characteristics check checkpoint class
  close cluster coalesce collate collation column columns comment comments commit committed
  compression concurrently configuration conflict connection constraint constraints content
  continue conversion copy cost create cross csv cube current cursor cycle data database day
  days deallocate dec decimal declare default defaults deferrable deferred definer delete
  delimiter delimiters depends desc describe detach dictionary disable discard distinct do
  document domain double drop each else enable encoding encrypted end enum escape event except
  exclude excluding exclusive execute exists explain export export_state extension extensions
  external extract false family fetch filter first following for force foreign forward freeze
  from full function functions generated glob global grant granted group grouping groups handler
  having header hold hour hours identity if ignore ilike immediate immutable implicit import in
  include including increment index indexes inherit inherits initially inline inner inout input
  insensitive insert install instead intersect interval into invoker is isnull isolation join
  json key label language large last lateral lambda leading leakproof left level like limit
  listen load local location lock locked logged macro map mapping match matched materialized
  maxvalue merge method microsecond microseconds millennia millennium millisecond milliseconds
  minute minutes minvalue mode month months move name names national natural nchar new next no
  none not nothing notify notnull nowait null nulls numeric object of off offset oids old on
  only operator option options or order ordinality others out outer over overlaps overlay
  overriding owned owner parallel parser partial partition partitioned passing password pivot
  pivot_longer pivot_wider placing plans policy position positional pragma preceding precision
  prepare prepared preserve primary prior privileges procedural procedure program publication
  qualify quarter quarters quote range read real reassign recheck recursive ref references
  referencing refresh reindex relative release rename repeatable replace replica reset respect
  restart restrict returning returns revoke right role rollback rollup rows rule sample savepoint
  schema schemas scope scroll search second seconds secret security select selectivity sequence
  sequences serializable server session set setof sets share show similar simple skip snapshot
  some sql stable standalone start statement statistics stdin stdout storage stored strict strip
  struct subscription substring summarize symmetric sysid system table tables tablespace
  tablesample temp template temporary text then ties time timestamp to trailing transaction
  transform treat trigger trim true truncate trusted try_cast type types unbounded uncommitted
  unencrypted union unique unknown unlisten unlogged unpivot until update use user using vacuum
  valid validate validator value values variable variadic varying verbose version view views
  virtual volatile week weeks when where whitespace window with within without work wrapper
  write xml year years yes zone
`);

export const DUCKDB_TYPES: string[] = words(`
  bigint bignum bit bitstring blob bool boolean bpchar bytea char date datetime decimal double
  enum float float4 float8 hugeint int int1 int2 int4 int8 integer interval json list logical
  long map numeric oid real short signed smallint string struct text time timestamp
  timestamp_ms timestamp_ns timestamp_s timestamptz timetz tinyint ubigint uhugeint uinteger
  union usmallint utinyint uuid varchar varint
`);

export const DUCKDB_RESERVED = new Set(
  words(`
    all analyse analyze and any array as asc asymmetric both case cast check collate column
    constraint create default deferrable desc describe distinct do else end except false fetch
    for foreign from grant group having in initially intersect into lateral leading limit not
    null offset on only or order pivot pivot_longer pivot_wider placing primary qualify
    references returning select show some summarize symmetric table then to trailing true union
    unique unpivot using variadic when where window with
  `),
);

const keywordSet = new Set(DUCKDB_KEYWORDS);
const typeSet = new Set(DUCKDB_TYPES);

export function isSQLKeyword(word: string): boolean {
  return keywordSet.has(word.toLowerCase());
}

export function isSQLType(word: string): boolean {
  return typeSet.has(word.toLowerCase());
}

// Multi-word keyword phrases offered as single completion items.
export const STATEMENT_STARTERS: string[] = [
  "SELECT",
  "WITH",
  "FROM",
  "INSERT INTO",
  "UPDATE",
  "DELETE FROM",
  "CREATE TABLE",
  "CREATE OR REPLACE TABLE",
  "CREATE VIEW",
  "CREATE OR REPLACE VIEW",
  "CREATE TEMP TABLE",
  "DROP TABLE",
  "DROP VIEW",
  "ALTER TABLE",
  "DESCRIBE",
  "SUMMARIZE",
  "EXPLAIN",
  "EXPLAIN ANALYZE",
  "COPY",
  "ATTACH",
  "DETACH",
  "INSTALL",
  "LOAD",
  "PIVOT",
  "UNPIVOT",
  "SHOW TABLES",
  "SHOW ALL TABLES",
  "PRAGMA",
  "SET",
  "USE",
  "EXPORT DATABASE",
  "IMPORT DATABASE",
];

export const CLAUSE_KEYWORDS: string[] = [
  "WHERE",
  "GROUP BY",
  "GROUP BY ALL",
  "ORDER BY",
  "ORDER BY ALL",
  "HAVING",
  "QUALIFY",
  "LIMIT",
  "OFFSET",
  "WINDOW",
  "JOIN",
  "INNER JOIN",
  "LEFT JOIN",
  "RIGHT JOIN",
  "FULL JOIN",
  "CROSS JOIN",
  "NATURAL JOIN",
  "ASOF JOIN",
  "POSITIONAL JOIN",
  "SEMI JOIN",
  "ANTI JOIN",
  "LEFT OUTER JOIN",
  "FULL OUTER JOIN",
  "ON",
  "USING",
  "UNION",
  "UNION ALL",
  "UNION BY NAME",
  "INTERSECT",
  "EXCEPT",
  "AS",
  "USING SAMPLE",
  "TABLESAMPLE",
  "PIVOT",
  "UNPIVOT",
];

export const EXPRESSION_KEYWORDS: string[] = [
  "DISTINCT",
  "DISTINCT ON",
  "ALL",
  "AS",
  "CASE",
  "WHEN",
  "THEN",
  "ELSE",
  "END",
  "AND",
  "OR",
  "NOT",
  "IN",
  "NOT IN",
  "BETWEEN",
  "LIKE",
  "NOT LIKE",
  "ILIKE",
  "IS NULL",
  "IS NOT NULL",
  "IS DISTINCT FROM",
  "EXISTS",
  "NOT EXISTS",
  "ASC",
  "DESC",
  "NULLS FIRST",
  "NULLS LAST",
  "OVER",
  "PARTITION BY",
  "ORDER BY",
  "ROWS BETWEEN",
  "RANGE BETWEEN",
  "UNBOUNDED PRECEDING",
  "UNBOUNDED FOLLOWING",
  "CURRENT ROW",
  "FILTER",
  "EXCLUDE",
  "REPLACE",
  "COLUMNS",
  "INTERVAL",
  "CAST",
  "TRY_CAST",
  "TRUE",
  "FALSE",
  "NULL",
  "SELECT",
  "FROM",
  "WHERE",
  "GROUP BY",
  "LIMIT",
];

const FUNCTION_SOURCE: Record<SQLFunctionKind, string> = {
  aggregate: `
count|count(expr)|统计行数（count(*)）或非空值个数；count(DISTINCT x) 去重计数
sum|sum(expr)|求和
avg|avg(expr)|平均值
mean|mean(expr)|平均值（avg 的别名）
min|min(expr)|最小值
max|max(expr)|最大值
median|median(expr)|中位数
mode|mode(expr)|众数（出现次数最多的值）
stddev|stddev(expr)|样本标准差
stddev_pop|stddev_pop(expr)|总体标准差
stddev_samp|stddev_samp(expr)|样本标准差
variance|variance(expr)|样本方差
var_pop|var_pop(expr)|总体方差
var_samp|var_samp(expr)|样本方差
string_agg|string_agg(expr, separator)|把一组值用分隔符拼成字符串
group_concat|group_concat(expr, separator)|同 string_agg
list|list(expr)|把一组值聚合为列表
array_agg|array_agg(expr)|把一组值聚合为列表
arg_max|arg_max(arg, val)|返回 val 最大那一行的 arg
arg_min|arg_min(arg, val)|返回 val 最小那一行的 arg
max_by|max_by(arg, val)|同 arg_max
min_by|min_by(arg, val)|同 arg_min
first|first(expr)|分组内第一个值
last|last(expr)|分组内最后一个值
any_value|any_value(expr)|分组内任意一个非空值
bool_and|bool_and(expr)|全部为真则为真
bool_or|bool_or(expr)|任一为真则为真
bit_and|bit_and(expr)|按位与聚合
bit_or|bit_or(expr)|按位或聚合
bit_xor|bit_xor(expr)|按位异或聚合
count_if|count_if(condition)|统计条件为真的行数
quantile_cont|quantile_cont(expr, q)|连续分位数（插值），q 取 0~1
quantile_disc|quantile_disc(expr, q)|离散分位数
quantile|quantile(expr, q)|分位数（同 quantile_disc）
approx_count_distinct|approx_count_distinct(expr)|近似去重计数（HyperLogLog）
approx_quantile|approx_quantile(expr, q)|近似分位数
histogram|histogram(expr)|返回 值→次数 的映射
corr|corr(y, x)|相关系数
covar_pop|covar_pop(y, x)|总体协方差
covar_samp|covar_samp(y, x)|样本协方差
regr_slope|regr_slope(y, x)|线性回归斜率
regr_intercept|regr_intercept(y, x)|线性回归截距
regr_r2|regr_r2(y, x)|线性回归决定系数 R²
product|product(expr)|连乘
entropy|entropy(expr)|信息熵
kurtosis|kurtosis(expr)|峰度
skewness|skewness(expr)|偏度
mad|mad(expr)|中位数绝对偏差
fsum|fsum(expr)|浮点精确求和（Kahan）
favg|favg(expr)|浮点精确平均
`,
  window: `
row_number|row_number() OVER (...)|分区内的行号，从 1 开始
rank|rank() OVER (...)|排名，并列后跳号
dense_rank|dense_rank() OVER (...)|排名，并列后不跳号
percent_rank|percent_rank() OVER (...)|百分位排名
cume_dist|cume_dist() OVER (...)|累积分布
ntile|ntile(n) OVER (...)|把分区平均分成 n 组并返回组号
lag|lag(expr, offset, default) OVER (...)|取前 offset 行的值
lead|lead(expr, offset, default) OVER (...)|取后 offset 行的值
first_value|first_value(expr) OVER (...)|窗口内第一个值
last_value|last_value(expr) OVER (...)|窗口内最后一个值
nth_value|nth_value(expr, n) OVER (...)|窗口内第 n 个值
`,
  numeric: `
abs|abs(x)|绝对值
ceil|ceil(x)|向上取整
ceiling|ceiling(x)|向上取整
floor|floor(x)|向下取整
round|round(x, digits)|四舍五入到指定小数位
trunc|trunc(x)|截断小数部分
sqrt|sqrt(x)|平方根
cbrt|cbrt(x)|立方根
pow|pow(x, y)|x 的 y 次方
power|power(x, y)|x 的 y 次方
exp|exp(x)|e 的 x 次方
ln|ln(x)|自然对数
log|log(x)|以 10 为底的对数
log2|log2(x)|以 2 为底的对数
log10|log10(x)|以 10 为底的对数
sign|sign(x)|符号（-1、0、1）
mod|mod(x, y)|取余
greatest|greatest(x, y, ...)|返回最大值
least|least(x, y, ...)|返回最小值
random|random()|0~1 之间的随机数
setseed|setseed(x)|设置随机种子
pi|pi()|圆周率
sin|sin(x)|正弦
cos|cos(x)|余弦
tan|tan(x)|正切
atan|atan(x)|反正切
atan2|atan2(y, x)|二参数反正切
degrees|degrees(x)|弧度转角度
radians|radians(x)|角度转弧度
gcd|gcd(x, y)|最大公约数
lcm|lcm(x, y)|最小公倍数
factorial|factorial(x)|阶乘
isnan|isnan(x)|是否为 NaN
isinf|isinf(x)|是否为无穷
isfinite|isfinite(x)|是否为有限数
bit_count|bit_count(x)|二进制中 1 的个数
`,
  string: `
length|length(str)|字符串长度（字符数）
strlen|strlen(str)|字符串字节长度
lower|lower(str)|转小写
upper|upper(str)|转大写
trim|trim(str, chars)|去掉首尾空白或指定字符
ltrim|ltrim(str, chars)|去掉开头空白或指定字符
rtrim|rtrim(str, chars)|去掉结尾空白或指定字符
lpad|lpad(str, len, fill)|左侧填充到指定长度
rpad|rpad(str, len, fill)|右侧填充到指定长度
replace|replace(str, from, to)|替换子串
substring|substring(str, start, length)|截取子串（从 1 开始）
substr|substr(str, start, length)|截取子串
left|left(str, n)|取左侧 n 个字符
right|right(str, n)|取右侧 n 个字符
concat|concat(a, b, ...)|拼接字符串（忽略 NULL）
concat_ws|concat_ws(sep, a, b, ...)|用分隔符拼接
contains|contains(str, search)|是否包含子串
starts_with|starts_with(str, prefix)|是否以前缀开头
ends_with|ends_with(str, suffix)|是否以后缀结尾
position|position(search IN str)|子串位置（从 1 开始，0 表示没有）
strpos|strpos(str, search)|子串位置
instr|instr(str, search)|子串位置
reverse|reverse(str)|反转字符串
repeat|repeat(str, n)|重复 n 次
split_part|split_part(str, sep, index)|按分隔符取第 index 段
string_split|string_split(str, sep)|按分隔符拆成列表
string_split_regex|string_split_regex(str, regex)|按正则拆成列表
regexp_matches|regexp_matches(str, regex)|是否匹配正则
regexp_replace|regexp_replace(str, regex, replacement, options)|正则替换
regexp_extract|regexp_extract(str, regex, group)|提取正则分组
regexp_extract_all|regexp_extract_all(str, regex, group)|提取全部匹配
regexp_full_match|regexp_full_match(str, regex)|整串是否匹配正则
md5|md5(str)|MD5 哈希
sha256|sha256(str)|SHA-256 哈希
hash|hash(value)|哈希值
format|format(fmt, args...)|fmt 风格格式化，如 format('{}-{}', a, b)
printf|printf(fmt, args...)|printf 风格格式化
ascii|ascii(str)|首字符的 ASCII 码
chr|chr(code)|ASCII 码转字符
unicode|unicode(str)|首字符的 Unicode 码点
levenshtein|levenshtein(a, b)|编辑距离
jaccard|jaccard(a, b)|Jaccard 相似度
damerau_levenshtein|damerau_levenshtein(a, b)|Damerau-Levenshtein 编辑距离
hamming|hamming(a, b)|汉明距离
translate|translate(str, from, to)|逐字符替换
strip_accents|strip_accents(str)|去除重音符号
url_encode|url_encode(str)|URL 编码
url_decode|url_decode(str)|URL 解码
to_base64|to_base64(blob)|Base64 编码
from_base64|from_base64(str)|Base64 解码
hex|hex(value)|转十六进制
unhex|unhex(str)|十六进制转值
bin|bin(value)|转二进制字符串
`,
  datetime: `
now|now()|当前时间戳
current_date|current_date|当前日期
current_timestamp|current_timestamp|当前时间戳
today|today()|当前日期
date_trunc|date_trunc(part, date)|按精度截断日期，如 'month'
datetrunc|datetrunc(part, date)|同 date_trunc
date_part|date_part(part, date)|提取日期部分，如 'year'
extract|extract(part FROM date)|提取日期部分
date_diff|date_diff(part, start, end)|两个日期相差的部分数
datediff|datediff(part, start, end)|同 date_diff
date_sub|date_sub(part, start, end)|两个日期之间的完整间隔数
date_add|date_add(date, interval)|日期加间隔
strftime|strftime(date, format)|日期格式化为字符串
strptime|strptime(str, format)|按格式把字符串解析为时间戳
make_date|make_date(year, month, day)|构造日期
make_time|make_time(hour, minute, second)|构造时间
make_timestamp|make_timestamp(y, m, d, h, mi, s)|构造时间戳
epoch|epoch(timestamp)|转为 Unix 秒
epoch_ms|epoch_ms(value)|毫秒时间戳与时间戳互转
to_timestamp|to_timestamp(seconds)|Unix 秒转时间戳
year|year(date)|年
month|month(date)|月
day|day(date)|日
hour|hour(ts)|时
minute|minute(ts)|分
second|second(ts)|秒
quarter|quarter(date)|季度
week|week(date)|ISO 周数
weekofyear|weekofyear(date)|ISO 周数
dayofweek|dayofweek(date)|星期几（0=周日）
isodow|isodow(date)|ISO 星期几（1=周一）
dayofyear|dayofyear(date)|一年中的第几天
dayname|dayname(date)|星期名称
monthname|monthname(date)|月份名称
last_day|last_day(date)|当月最后一天
age|age(ts1, ts2)|两个时间戳之间的间隔
time_bucket|time_bucket(width, ts, origin)|按固定宽度分桶
timezone|timezone(zone, ts)|时区转换
to_years|to_years(n)|n 年的间隔
to_months|to_months(n)|n 个月的间隔
to_days|to_days(n)|n 天的间隔
to_hours|to_hours(n)|n 小时的间隔
to_minutes|to_minutes(n)|n 分钟的间隔
to_seconds|to_seconds(n)|n 秒的间隔
`,
  list: `
list_value|list_value(a, b, ...)|构造列表，如 [a, b]
list_transform|list_transform(list, x -> expr)|对每个元素做变换
list_filter|list_filter(list, x -> cond)|按条件过滤元素
list_reduce|list_reduce(list, (a, b) -> expr)|归约列表
list_aggregate|list_aggregate(list, name)|对列表做聚合，如 'sum'
list_sort|list_sort(list)|升序排序
list_reverse_sort|list_reverse_sort(list)|降序排序
list_distinct|list_distinct(list)|去重
list_unique|list_unique(list)|去重后的个数
list_contains|list_contains(list, element)|是否包含元素
list_position|list_position(list, element)|元素位置（从 1 开始）
list_concat|list_concat(a, b)|拼接列表
list_slice|list_slice(list, begin, end)|截取子列表
list_zip|list_zip(a, b, ...)|按位置合并成结构列表
list_has_any|list_has_any(a, b)|是否有任一公共元素
list_has_all|list_has_all(a, b)|a 是否包含 b 的全部元素
list_sum|list_sum(list)|列表求和
list_min|list_min(list)|列表最小值
list_max|list_max(list)|列表最大值
list_extract|list_extract(list, index)|取第 index 个元素（从 1 开始）
array_length|array_length(list)|列表长度
len|len(list)|列表或字符串长度
unnest|unnest(list)|把列表展开为多行
flatten|flatten(list_of_lists)|展平嵌套列表
array_to_string|array_to_string(list, sep)|把列表拼成字符串
generate_series|generate_series(start, stop, step)|生成序列（含终点）
range|range(start, stop, step)|生成序列（不含终点）
`,
  struct: `
struct_pack|struct_pack(name := value, ...)|构造结构体
struct_extract|struct_extract(struct, name)|读取结构体字段
struct_insert|struct_insert(struct, name := value)|给结构体添加字段
row|row(a, b, ...)|构造无名结构体
map|map(keys, values)|构造映射
map_from_entries|map_from_entries(entries)|由键值结构列表构造映射
map_keys|map_keys(map)|映射的键列表
map_values|map_values(map)|映射的值列表
map_extract|map_extract(map, key)|按键取值（返回列表）
map_entries|map_entries(map)|映射的键值结构列表
element_at|element_at(map, key)|按键取值
cardinality|cardinality(map)|映射的元素个数
`,
  json: `
json_extract|json_extract(json, path)|按路径取 JSON 值
json_extract_string|json_extract_string(json, path)|按路径取 JSON 值并转为字符串
json_value|json_value(json, path)|按路径取标量值
json_keys|json_keys(json)|对象的键列表
json_array_length|json_array_length(json)|数组长度
json_type|json_type(json)|JSON 值类型
json_valid|json_valid(str)|是否为合法 JSON
json_object|json_object(key, value, ...)|构造 JSON 对象
json_group_array|json_group_array(expr)|聚合为 JSON 数组
json_group_object|json_group_object(key, value)|聚合为 JSON 对象
to_json|to_json(value)|转为 JSON
from_json|from_json(json, structure)|按结构解析 JSON
json_transform|json_transform(json, structure)|按结构转换 JSON
`,
  conditional: `
coalesce|coalesce(a, b, ...)|返回第一个非空值
nullif|nullif(a, b)|a 等于 b 时返回 NULL
ifnull|ifnull(a, b)|a 为 NULL 时返回 b
if|if(cond, then, else)|条件表达式
typeof|typeof(value)|值的类型名
try_cast|try_cast(value AS type)|转换失败时返回 NULL
cast|cast(value AS type)|类型转换
try|try(expr)|表达式出错时返回 NULL
`,
  table: `
read_csv|read_csv(path, ...)|读取 CSV 文件
read_csv_auto|read_csv_auto(path)|自动推断格式读取 CSV
read_parquet|read_parquet(path)|读取 Parquet 文件
read_json|read_json(path)|读取 JSON 文件
read_json_auto|read_json_auto(path)|自动推断格式读取 JSON
read_ndjson|read_ndjson(path)|读取按行分隔的 JSON
read_text|read_text(path)|读取文本文件内容
read_blob|read_blob(path)|读取二进制文件内容
glob|glob(pattern)|列出匹配的文件路径
sniff_csv|sniff_csv(path)|推断 CSV 的方言和列类型
parquet_schema|parquet_schema(path)|查看 Parquet 的模式
parquet_metadata|parquet_metadata(path)|查看 Parquet 的元数据
duckdb_tables|duckdb_tables()|列出所有表
duckdb_views|duckdb_views()|列出所有视图
duckdb_columns|duckdb_columns()|列出所有字段
duckdb_schemas|duckdb_schemas()|列出所有 schema
duckdb_databases|duckdb_databases()|列出所有数据库
duckdb_functions|duckdb_functions()|列出所有函数
duckdb_settings|duckdb_settings()|列出所有设置
duckdb_extensions|duckdb_extensions()|列出所有扩展
pragma_table_info|pragma_table_info(table)|查看表的字段信息
`,
  system: `
current_database|current_database()|当前数据库名
current_schema|current_schema()|当前 schema
current_setting|current_setting(name)|读取设置值
version|version()|DuckDB 版本
uuid|uuid()|生成随机 UUID
gen_random_uuid|gen_random_uuid()|生成随机 UUID
getenv|getenv(name)|读取环境变量
error|error(message)|抛出错误
`,
};

export const DUCKDB_FUNCTIONS: SQLFunctionInfo[] = (
  Object.entries(FUNCTION_SOURCE) as [SQLFunctionKind, string][]
).flatMap(([kind, source]) =>
  source
    .split("\n")
    .map((line) => line.trim())
    .filter(Boolean)
    .map((line) => {
      const [name, signature, description] = line.split("|");
      return { name, signature, description, kind };
    }),
);

const functionIndex = new Map<string, SQLFunctionInfo>(
  DUCKDB_FUNCTIONS.map((item) => [item.name.toLowerCase(), item]),
);

export function findSQLFunction(name: string): SQLFunctionInfo | undefined {
  return functionIndex.get(name.toLowerCase());
}

// Words that are both functions and keywords stay keywords for highlighting so
// that e.g. LEFT JOIN is not painted as a function.
export const DUCKDB_BUILTIN_NAMES: string[] = DUCKDB_FUNCTIONS.map((item) =>
  item.name.toLowerCase(),
).filter((name) => !keywordSet.has(name) && !typeSet.has(name));
