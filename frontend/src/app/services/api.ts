import { HttpClient, HttpHeaders } from '@angular/common/http';
import { Injectable } from '@angular/core';

@Injectable({
  providedIn: 'root'
})
export class ApiService {
  private estoqueUrl = 'http://localhost:8081';
  private faturamentoUrl = 'http://localhost:8082';

  constructor(private http: HttpClient) {}

  getProdutos() {
    return this.http.get(`${this.estoqueUrl}/produtos`);
  }

  criarProduto(data: { codigo: string; descricao: string; saldo: number }) {
    return this.http.post(`${this.estoqueUrl}/produtos`, data);
  }

  excluirProduto(id: number) {
    return this.http.delete(`${this.estoqueUrl}/produtos/${id}`);
  }

  getNotas() {
    return this.http.get(`${this.faturamentoUrl}/notas`);
  }

  criarNota(data: { itens: { produtoId: number; quantidade: number }[] }) {
    return this.http.post(`${this.faturamentoUrl}/notas`, data);
  }

  imprimirNota(id: number) {
    const headers = new HttpHeaders({
      'Idempotency-Key': crypto.randomUUID()
    });
    return this.http.post(`${this.faturamentoUrl}/notas/${id}/imprimir`, {}, { headers });
  }
}