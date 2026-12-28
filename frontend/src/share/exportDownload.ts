export interface ExportTicketResponse {
  url: string;
  filename: string;
}

export function downloadExportTicket(ticket: ExportTicketResponse): void {
  if (!ticket.url || !ticket.filename) {
    throw new Error("服务端未返回有效的下载地址");
  }
  const link = document.createElement("a");
  link.href = ticket.url;
  link.download = ticket.filename;
  link.rel = "noopener";
  link.style.display = "none";
  document.body.appendChild(link);
  link.click();
  link.remove();
}
