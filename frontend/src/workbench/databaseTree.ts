import type { DatabaseRef, TableRef } from "../types";
import type { AssetDatabaseNode, AssetSchemaNode } from "./model";

export function buildDatabaseTree(
  databaseRefs: DatabaseRef[],
  tables: TableRef[],
  query: string,
): AssetDatabaseNode[] {
  const databases = new Map<string, AssetDatabaseNode>();

  for (const database of databaseRefs) {
    databases.set(database.name, {
      database,
      schemas: [],
      tableCount: 0,
    });
  }

  const schemaMaps = new Map<string, Map<string, AssetSchemaNode>>();
  for (const table of tables) {
    let databaseNode = databases.get(table.catalog);
    if (!databaseNode) {
      databaseNode = {
        database: {
          name: table.catalog,
          path: "",
          type: "catalog",
          readOnly: false,
          isCurrent: table.catalog === "workspace",
        },
        schemas: [],
        tableCount: 0,
      };
      databases.set(table.catalog, databaseNode);
    }
    let schemaMap = schemaMaps.get(table.catalog);
    if (!schemaMap) {
      schemaMap = new Map();
      schemaMaps.set(table.catalog, schemaMap);
    }
    let schemaNode = schemaMap.get(table.schema);
    if (!schemaNode) {
      schemaNode = { name: table.schema, tables: [] };
      schemaMap.set(table.schema, schemaNode);
      databaseNode.schemas.push(schemaNode);
    }
    schemaNode.tables.push(table);
    databaseNode.tableCount += 1;
  }

  return [...databases.values()]
    .map((databaseNode) => {
      databaseNode.schemas.sort((left, right) => {
        if ((left.name === "main") !== (right.name === "main")) {
          return left.name === "main" ? -1 : 1;
        }
        return left.name.localeCompare(right.name, "zh-CN");
      });
      for (const schema of databaseNode.schemas) {
        schema.tables.sort((left, right) =>
          left.name.localeCompare(right.name, "zh-CN", {
            numeric: true,
            sensitivity: "base",
          }),
        );
      }
      if (!query) return databaseNode;

      const databaseText = [
        databaseNode.database.name,
        databaseNode.database.path,
        databaseNode.database.type,
      ]
        .join(" ")
        .toLocaleLowerCase();
      if (databaseText.includes(query)) return databaseNode;

      const matchingSchemas = databaseNode.schemas
        .map((schema) => {
          if (schema.name.toLocaleLowerCase().includes(query)) return schema;
          const matchingTables = schema.tables.filter((table) =>
            `${schema.name}.${table.name}`.toLocaleLowerCase().includes(query),
          );
          return matchingTables.length > 0
            ? { ...schema, tables: matchingTables }
            : null;
        })
        .filter((schema): schema is AssetSchemaNode => schema !== null);
      if (matchingSchemas.length === 0) return null;
      return {
        ...databaseNode,
        schemas: matchingSchemas,
        tableCount: matchingSchemas.reduce(
          (total, schema) => total + schema.tables.length,
          0,
        ),
      };
    })
    .filter((databaseNode): databaseNode is AssetDatabaseNode => databaseNode !== null)
    .sort((left, right) => {
      if (left.database.isCurrent !== right.database.isCurrent) {
        return left.database.isCurrent ? -1 : 1;
      }
      return left.database.name.localeCompare(right.database.name, "zh-CN");
    });
}
