declare module "pdfmake/build/pdfmake.js" {
  const pdfMake: {
    addVirtualFileSystem(fonts: Record<string,string>): void;
    createPdf(definition: object): {
      getBuffer(callback:(data:Uint8Array)=>void): void;
    };
  };
  export default pdfMake;
}
declare module "pdfmake/build/vfs_fonts.js" {
  const fonts: Record<string,string>;
  export default fonts;
}
